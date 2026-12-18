package notessync

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/zalando/go-keyring"

	"decora/internal/settings"
)

const (
	KeychainService    = "decora.notes.google"
	SecretClientSecret = "client_secret"
	SecretRefreshToken = "refresh_token"

	DriveScope = "https://www.googleapis.com/auth/drive.file"

	DefaultAuthURL  = "https://accounts.google.com/o/oauth2/v2/auth"
	DefaultTokenURL = "https://oauth2.googleapis.com/token"
	DefaultDriveURL = "https://www.googleapis.com"

	SettingClientID     = "notes_google_client_id"
	SettingFolderName   = "notes_google_folder_name"
	SettingFolderID     = "notes_google_folder_id"
	SettingEmail        = "notes_google_email"
	SettingLastSyncedAt = "notes_google_last_synced_at"
	SettingStatus       = "notes_google_status"
	SettingLastError    = "notes_google_last_error"

	DefaultFolderName = "Decora Notes"
	BackupFileName    = "decora-notes.json"
)

var (
	ErrNotConfigured   = errors.New("google_client_not_configured")
	ErrNotConnected    = errors.New("google_not_connected")
	ErrReconnectNeeded = errors.New("google_reconnect_needed")
)

type Config struct {
	AuthURL     string
	TokenURL    string
	DriveURL    string
	HTTPClient  *http.Client
	OpenBrowser func(string) error
	Now         func() time.Time
}

type SecretStore interface {
	Set(service, user, secret string) error
	Get(service, user string) (string, error)
	Delete(service, user string) error
}

type keyringStore struct{}

func (keyringStore) Set(service, user, secret string) error {
	return keyring.Set(service, user, secret)
}
func (keyringStore) Get(service, user string) (string, error) { return keyring.Get(service, user) }
func (keyringStore) Delete(service, user string) error        { return keyring.Delete(service, user) }

type Status struct {
	Configured   bool   `json:"configured"`
	Connected    bool   `json:"connected"`
	SecretStored bool   `json:"secretStored"`
	ClientID     string `json:"clientId"`
	FolderName   string `json:"folderName"`
	FolderID     string `json:"folderId"`
	Email        string `json:"email"`
	LastSyncedAt string `json:"lastSyncedAt"`
	State        string `json:"state"`
	Error        string `json:"error,omitempty"`
}

type Service struct {
	db       *sql.DB
	settings *settings.Service
	secrets  SecretStore
	cfg      Config

	tokenMu      sync.Mutex
	accessToken  string
	accessExpiry time.Time
}

func New(db *sql.DB, settingsSvc *settings.Service, secrets SecretStore, cfg Config) *Service {
	if cfg.AuthURL == "" {
		cfg.AuthURL = DefaultAuthURL
	}
	if cfg.TokenURL == "" {
		cfg.TokenURL = DefaultTokenURL
	}
	if cfg.DriveURL == "" {
		cfg.DriveURL = DefaultDriveURL
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 30 * time.Second}
	}
	if cfg.OpenBrowser == nil {
		cfg.OpenBrowser = openSystemBrowser
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Service{db: db, settings: settingsSvc, secrets: secrets, cfg: cfg}
}

func NewWithKeychain(db *sql.DB, settingsSvc *settings.Service) *Service {
	return New(db, settingsSvc, keyringStore{}, Config{})
}

func openSystemBrowser(target string) error {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		command = exec.Command("open", target)
	case "windows":
		command = exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
	default:
		command = exec.Command("xdg-open", target)
	}
	return command.Start()
}

func (s *Service) getSecret(account string) (string, error) {
	if s.secrets == nil {
		return "", errors.New("secure storage is unavailable")
	}
	return s.secrets.Get(KeychainService, account)
}

func (s *Service) clientCredentials(ctx context.Context) (string, string, error) {
	id, ok, err := s.settings.Get(ctx, SettingClientID)
	if err != nil {
		return "", "", err
	}
	if !ok || strings.TrimSpace(id) == "" {
		return "", "", ErrNotConfigured
	}
	secret, err := s.getSecret(SecretClientSecret)
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return "", "", ErrNotConfigured
		}
		return "", "", fmt.Errorf("could not read the Google OAuth client secret from the OS keychain: %w", err)
	}
	if strings.TrimSpace(secret) == "" {
		return "", "", ErrNotConfigured
	}
	return strings.TrimSpace(id), secret, nil
}

// Configure stores the owner-supplied OAuth client id and folder name in
// SQLite, and the client secret only in the OS keychain.
func (s *Service) Configure(ctx context.Context, clientID, clientSecret, folderName string) (Status, error) {
	clientID = strings.TrimSpace(clientID)
	clientSecret = strings.TrimSpace(clientSecret)
	folderName = strings.TrimSpace(folderName)
	if clientID == "" {
		status, _ := s.Status(ctx)
		return status, errors.New("enter the Google OAuth Client ID")
	}
	if !strings.HasSuffix(clientID, ".apps.googleusercontent.com") {
		status, _ := s.Status(ctx)
		return status, errors.New("the Google OAuth Client ID should end with .apps.googleusercontent.com")
	}
	existingSecret, secretErr := s.getSecret(SecretClientSecret)
	if secretErr != nil && !errors.Is(secretErr, keyring.ErrNotFound) {
		status, _ := s.Status(ctx)
		return status, fmt.Errorf("could not read the Google OAuth client secret from the OS keychain: %w", secretErr)
	}
	if clientSecret == "" && strings.TrimSpace(existingSecret) == "" {
		status, _ := s.Status(ctx)
		return status, errors.New("enter the Google OAuth Client secret")
	}
	if folderName == "" {
		folderName = DefaultFolderName
	}
	if strings.ContainsAny(folderName, "\r\n") || len(folderName) > 100 {
		status, _ := s.Status(ctx)
		return status, errors.New("the Drive folder name must be one line of at most 100 characters")
	}
	previousClient, _, _ := s.settings.Get(ctx, SettingClientID)
	previousFolder, _, _ := s.settings.Get(ctx, SettingFolderName)
	if clientSecret != "" {
		if err := s.secrets.Set(KeychainService, SecretClientSecret, clientSecret); err != nil {
			status, _ := s.Status(ctx)
			return status, fmt.Errorf("store the Google client secret in the OS keychain: %w", err)
		}
	}
	if err := s.settings.Set(ctx, SettingClientID, clientID); err != nil {
		status, _ := s.Status(ctx)
		return status, err
	}
	if err := s.settings.Set(ctx, SettingFolderName, folderName); err != nil {
		status, _ := s.Status(ctx)
		return status, err
	}
	if (previousClient != "" && previousClient != clientID) || (previousFolder != "" && previousFolder != folderName) {
		_, _ = s.Disconnect(ctx)
		_ = s.settings.Set(ctx, SettingFolderID, "")
		_ = s.settings.Set(ctx, SettingEmail, "")
	}
	return s.Status(ctx)
}

func (s *Service) Status(ctx context.Context) (Status, error) {
	status := Status{FolderName: DefaultFolderName, State: "not_configured"}
	if s.settings == nil {
		return status, nil
	}
	if status.ClientID, _ = s.getSetting(ctx, SettingClientID, ""); status.ClientID == "" {
		if name, _ := s.getSetting(ctx, SettingFolderName, DefaultFolderName); name != "" {
			status.FolderName = name
		}
		return status, nil
	}
	status.FolderName, _ = s.getSetting(ctx, SettingFolderName, DefaultFolderName)
	status.FolderID, _ = s.getSetting(ctx, SettingFolderID, "")
	status.Email, _ = s.getSetting(ctx, SettingEmail, "")
	status.LastSyncedAt, _ = s.getSetting(ctx, SettingLastSyncedAt, "")
	_, secretErr := s.getSecret(SecretClientSecret)
	if secretErr != nil && !errors.Is(secretErr, keyring.ErrNotFound) {
		return status, nil
	}
	status.SecretStored = secretErr == nil
	_, refreshErr := s.getSecret(SecretRefreshToken)
	if refreshErr != nil && !errors.Is(refreshErr, keyring.ErrNotFound) {
		return status, nil
	}
	status.Connected = refreshErr == nil
	status.Configured = status.ClientID != "" && status.SecretStored
	status.Error, _ = s.getSetting(ctx, SettingLastError, "")
	switch {
	case !status.Configured:
		status.State = "not_configured"
	case !status.Connected:
		status.State = "disconnected"
	case status.Error != "":
		status.State = "error"
	case status.LastSyncedAt != "":
		status.State = "synced"
	default:
		status.State = "connected"
	}
	return status, nil
}

func (s *Service) getSetting(ctx context.Context, key, fallback string) (string, error) {
	value, ok, err := s.settings.Get(ctx, key)
	if err != nil {
		return fallback, err
	}
	if !ok {
		return fallback, nil
	}
	return value, nil
}

func (s *Service) invalidateAccess() {
	s.tokenMu.Lock()
	defer s.tokenMu.Unlock()
	s.accessToken = ""
	s.accessExpiry = time.Time{}
}

func (s *Service) setAccess(token string, expiresIn int64) {
	s.tokenMu.Lock()
	defer s.tokenMu.Unlock()
	if expiresIn <= 0 {
		expiresIn = 3600
	}
	s.accessToken = token
	s.accessExpiry = s.cfg.Now().Add(time.Duration(expiresIn)*time.Second - time.Minute)
}

func (s *Service) AccessToken(ctx context.Context) (string, error) {
	s.tokenMu.Lock()
	if s.accessToken != "" && s.cfg.Now().Before(s.accessExpiry) {
		token := s.accessToken
		s.tokenMu.Unlock()
		return token, nil
	}
	s.tokenMu.Unlock()

	clientID, clientSecret, err := s.clientCredentials(ctx)
	if err != nil {
		return "", err
	}
	refreshToken, err := s.getSecret(SecretRefreshToken)
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return "", ErrNotConnected
		}
		return "", fmt.Errorf("could not read the Google refresh token from the OS keychain: %w", err)
	}
	if strings.TrimSpace(refreshToken) == "" {
		return "", ErrNotConnected
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)
	token, err := s.tokenRequest(ctx, clientID, clientSecret, form)
	if err != nil {
		return "", err
	}
	s.setAccess(token.AccessToken, token.ExpiresIn)
	return token.AccessToken, nil
}

type tokenResponse struct {
	AccessToken      string `json:"access_token"`
	RefreshToken     string `json:"refresh_token"`
	ExpiresIn        int64  `json:"expires_in"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

func (s *Service) tokenRequest(ctx context.Context, clientID, clientSecret string, form url.Values) (tokenResponse, error) {
	form.Set("client_id", clientID)
	form.Set("client_secret", clientSecret)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return tokenResponse{}, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := s.cfg.HTTPClient.Do(request)
	if err != nil {
		return tokenResponse{}, err
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	var token tokenResponse
	_ = json.Unmarshal(body, &token)
	if response.StatusCode != http.StatusOK {
		if token.Error == "invalid_grant" {
			return tokenResponse{}, ErrReconnectNeeded
		}
		message := token.ErrorDescription
		if message == "" {
			message = strings.TrimSpace(string(body))
		}
		return tokenResponse{}, fmt.Errorf("google token request failed: %s", message)
	}
	if token.AccessToken == "" {
		return tokenResponse{}, errors.New("google token response did not include an access token")
	}
	return token, nil
}

func randomToken(bytesLen int) (string, error) {
	buf := make([]byte, bytesLen)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func oauthConnect(ctx context.Context, cfg Config, clientID, clientSecret string, secrets SecretStore) error {
	verifier, err := randomToken(64)
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	state, err := randomToken(32)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("start google callback listener: %w", err)
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	redirectURI := fmt.Sprintf("http://127.0.0.1:%d/oauth2callback", port)

	query := url.Values{}
	query.Set("client_id", clientID)
	query.Set("redirect_uri", redirectURI)
	query.Set("response_type", "code")
	query.Set("scope", DriveScope)
	query.Set("state", state)
	query.Set("code_challenge", challenge)
	query.Set("code_challenge_method", "S256")
	query.Set("access_type", "offline")
	query.Set("prompt", "consent")
	authURL := cfg.AuthURL + "?" + query.Encode()

	type callbackResult struct{ code, state, err string }
	results := make(chan callbackResult, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/oauth2callback", func(w http.ResponseWriter, r *http.Request) {
		values := r.URL.Query()
		result := callbackResult{code: values.Get("code"), state: values.Get("state"), err: values.Get("error")}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		message := "Google sign-in complete. You can close this window and return to Decora."
		if result.err != "" || result.code == "" {
			w.WriteHeader(http.StatusBadRequest)
			message = "Google sign-in failed. Return to Decora and try again."
		}
		fmt.Fprintf(w, "<!doctype html><meta charset=\"utf-8\"><title>Decora</title><body style=\"font-family:system-ui;padding:40px\">%s</body>", message)
		select {
		case results <- result:
		default:
		}
	})
	server := &http.Server{Handler: mux}
	go func() { _ = server.Serve(listener) }()
	defer server.Close()

	if err := cfg.OpenBrowser(authURL); err != nil {
		return fmt.Errorf("open the browser: %w", err)
	}
	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	var code string
	select {
	case result := <-results:
		if result.err != "" {
			return fmt.Errorf("google_sign_in_denied: %s", result.err)
		}
		if result.state != state {
			return errors.New("google_sign_in_state_mismatch")
		}
		code = result.code
	case <-waitCtx.Done():
		return errors.New("google_sign_in_timeout")
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("code_verifier", verifier)
	helper := &Service{cfg: cfg, secrets: secrets}
	token, err := helper.tokenRequest(ctx, clientID, clientSecret, form)
	if err != nil {
		return err
	}
	if token.RefreshToken == "" {
		return errors.New("google_no_refresh_token: remove Decora from your Google account access and try again")
	}
	if err := secrets.Set(KeychainService, SecretRefreshToken, token.RefreshToken); err != nil {
		return fmt.Errorf("store the Google refresh token in the OS keychain: %w", err)
	}
	return nil
}

// Connect explicitly starts Google OAuth and prepares the Drive folder. It is
// only called from the owner's Connect action — never from startup or Status.
func (s *Service) Connect(ctx context.Context) (Status, error) {
	clientID, clientSecret, err := s.clientCredentials(ctx)
	if err != nil {
		return s.Status(ctx)
	}
	if err := oauthConnect(ctx, s.cfg, clientID, clientSecret, s.secrets); err != nil {
		s.setError(ctx, err.Error())
		status, _ := s.Status(ctx)
		return status, err
	}
	s.invalidateAccess()
	token, err := s.AccessToken(ctx)
	if err != nil {
		s.setError(ctx, err.Error())
		status, _ := s.Status(ctx)
		return status, err
	}
	s.setAccess(token, 3600)
	folderID, err := s.ensureFolder(ctx, token)
	if err != nil {
		s.setError(ctx, err.Error())
		status, _ := s.Status(ctx)
		return status, err
	}
	if err := s.settings.Set(ctx, SettingFolderID, folderID); err != nil {
		status, _ := s.Status(ctx)
		return status, err
	}
	if email, err := s.ownerEmail(ctx, token); err == nil && email != "" {
		_ = s.settings.Set(ctx, SettingEmail, email)
	}
	_ = s.settings.Set(ctx, SettingLastError, "")
	_ = s.settings.Set(ctx, SettingStatus, "connected")
	return s.Status(ctx)
}

func (s *Service) Disconnect(ctx context.Context) (Status, error) {
	s.invalidateAccess()
	if s.secrets != nil {
		err := s.secrets.Delete(KeychainService, SecretRefreshToken)
		if err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return s.Status(ctx)
		}
	}
	if s.settings != nil {
		_ = s.settings.Set(ctx, SettingFolderID, "")
		_ = s.settings.Set(ctx, SettingEmail, "")
		_ = s.settings.Set(ctx, SettingLastError, "")
		_ = s.settings.Set(ctx, SettingStatus, "disconnected")
	}
	return s.Status(ctx)
}

func (s *Service) setError(ctx context.Context, message string) {
	if s.settings == nil {
		return
	}
	_ = s.settings.Set(ctx, SettingLastError, message)
	_ = s.settings.Set(ctx, SettingStatus, "error")
}

func (s *Service) doRequest(ctx context.Context, method, target string, body []byte, contentType string) ([]byte, error) {
	token, err := s.AccessToken(ctx)
	if err != nil {
		return nil, err
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response, err := s.cfg.HTTPClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, readErr := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if readErr != nil {
		return nil, readErr
	}
	if response.StatusCode == http.StatusUnauthorized {
		s.invalidateAccess()
		return nil, ErrReconnectNeeded
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("google drive request failed (%d): %s", response.StatusCode, strings.TrimSpace(string(data)))
	}
	return data, nil
}

func (s *Service) ownerEmail(ctx context.Context, _ string) (string, error) {
	data, err := s.doRequest(ctx, http.MethodGet, s.cfg.DriveURL+"/drive/v3/about?fields=user(emailAddress)", nil, "")
	if err != nil {
		return "", err
	}
	var payload struct {
		User struct {
			EmailAddress string `json:"emailAddress"`
		} `json:"user"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return "", err
	}
	return payload.User.EmailAddress, nil
}

func (s *Service) ensureFolder(ctx context.Context, _ string) (string, error) {
	if id, ok, _ := s.settings.Get(ctx, SettingFolderID); ok && strings.TrimSpace(id) != "" {
		return id, nil
	}
	name, ok, err := s.settings.Get(ctx, SettingFolderName)
	if err != nil {
		return "", err
	}
	if !ok || strings.TrimSpace(name) == "" {
		name = DefaultFolderName
	}
	escaped := strings.ReplaceAll(name, "'", "\\'")
	query := url.Values{}
	query.Set("q", fmt.Sprintf("name = '%s' and mimeType = 'application/vnd.google-apps.folder' and trashed = false", escaped))
	query.Set("spaces", "drive")
	query.Set("fields", "files(id,name)")
	query.Set("pageSize", "10")
	data, err := s.doRequest(ctx, http.MethodGet, s.cfg.DriveURL+"/drive/v3/files?"+query.Encode(), nil, "")
	if err != nil {
		return "", err
	}
	var list struct {
		Files []struct {
			ID string `json:"id"`
		} `json:"files"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return "", err
	}
	if len(list.Files) > 0 {
		return list.Files[0].ID, nil
	}
	payload, _ := json.Marshal(map[string]any{
		"name":     name,
		"mimeType": "application/vnd.google-apps.folder",
	})
	created, err := s.doRequest(ctx, http.MethodPost, s.cfg.DriveURL+"/drive/v3/files?fields=id", payload, "application/json")
	if err != nil {
		return "", err
	}
	var file struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created, &file); err != nil {
		return "", err
	}
	if file.ID == "" {
		return "", errors.New("google drive did not return a folder id")
	}
	return file.ID, nil
}

func (s *Service) findSnapshot(ctx context.Context, folderID string) (string, []byte, error) {
	folderID = strings.TrimSpace(folderID)
	if folderID == "" {
		return "", nil, errors.New("google drive folder is not configured")
	}
	query := url.Values{}
	query.Set("q", fmt.Sprintf("name = '%s' and '%s' in parents and trashed = false", BackupFileName, strings.ReplaceAll(folderID, "'", "\\'")))
	query.Set("spaces", "drive")
	query.Set("fields", "files(id,name)")
	query.Set("pageSize", "10")
	data, err := s.doRequest(ctx, http.MethodGet, s.cfg.DriveURL+"/drive/v3/files?"+query.Encode(), nil, "")
	if err != nil {
		return "", nil, err
	}
	var list struct {
		Files []struct {
			ID string `json:"id"`
		} `json:"files"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return "", nil, err
	}
	if len(list.Files) == 0 {
		return "", nil, nil
	}
	id := list.Files[0].ID
	content, err := s.doRequest(ctx, http.MethodGet, s.cfg.DriveURL+"/drive/v3/files/"+url.PathEscape(id)+"?alt=media", nil, "")
	if err != nil {
		return "", nil, err
	}
	return id, content, nil
}

func (s *Service) uploadSnapshot(ctx context.Context, folderID, fileID string, data []byte) (string, error) {
	if fileID != "" {
		_, err := s.doRequest(ctx, http.MethodPatch, s.cfg.DriveURL+"/upload/drive/v3/files/"+url.PathEscape(fileID)+"?uploadType=media", data, "application/json")
		return fileID, err
	}
	metadata, _ := json.Marshal(map[string]any{
		"name":     BackupFileName,
		"parents":  []string{folderID},
		"mimeType": "application/json",
	})
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	metaHeader := make(textproto.MIMEHeader)
	metaHeader.Set("Content-Type", "application/json; charset=UTF-8")
	metaPart, _ := writer.CreatePart(metaHeader)
	_, _ = metaPart.Write(metadata)
	mediaHeader := make(textproto.MIMEHeader)
	mediaHeader.Set("Content-Type", "application/json")
	mediaPart, _ := writer.CreatePart(mediaHeader)
	_, _ = mediaPart.Write(data)
	_ = writer.Close()
	created, err := s.doRequest(ctx, http.MethodPost, s.cfg.DriveURL+"/upload/drive/v3/files?uploadType=multipart&fields=id", body.Bytes(), writer.FormDataContentType())
	if err != nil {
		return "", err
	}
	var file struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created, &file); err != nil {
		return "", err
	}
	return file.ID, nil
}

type SyncFolder struct {
	ID        string `json:"id"`
	ParentID  string `json:"parentId,omitempty"`
	Name      string `json:"name"`
	SortOrder int    `json:"sortOrder"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type SyncNote struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	Icon      string `json:"icon,omitempty"`
	ParentID  string `json:"parentId,omitempty"`
	FolderID  string `json:"folderId,omitempty"`
	SortOrder int    `json:"sortOrder"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
	DeletedAt string `json:"deletedAt,omitempty"`
}

type Snapshot struct {
	Version    int          `json:"version"`
	ExportedAt string       `json:"exportedAt"`
	Folders    []SyncFolder `json:"folders"`
	Notes      []SyncNote   `json:"notes"`
}

func (s *Service) loadLocal(ctx context.Context) (Snapshot, error) {
	snapshot := Snapshot{Version: 1, Folders: []SyncFolder{}, Notes: []SyncNote{}}
	folderRows, err := s.db.QueryContext(ctx, `SELECT id, COALESCE(parent_folder_id,''), name, sort_order, created_at, updated_at FROM note_folders`)
	if err != nil {
		return snapshot, err
	}
	for folderRows.Next() {
		var f SyncFolder
		if err := folderRows.Scan(&f.ID, &f.ParentID, &f.Name, &f.SortOrder, &f.CreatedAt, &f.UpdatedAt); err != nil {
			folderRows.Close()
			return snapshot, err
		}
		snapshot.Folders = append(snapshot.Folders, f)
	}
	if err := folderRows.Close(); err != nil {
		return snapshot, err
	}
	noteRows, err := s.db.QueryContext(ctx, `SELECT id, title, content, COALESCE(icon,''), COALESCE(parent_id,''),
		COALESCE(folder_id,''), sort_order, created_at, updated_at, COALESCE(deleted_at,'')
		FROM notes`)
	if err != nil {
		return snapshot, err
	}
	for noteRows.Next() {
		var n SyncNote
		if err := noteRows.Scan(&n.ID, &n.Title, &n.Content, &n.Icon, &n.ParentID, &n.FolderID,
			&n.SortOrder, &n.CreatedAt, &n.UpdatedAt, &n.DeletedAt); err != nil {
			noteRows.Close()
			return snapshot, err
		}
		snapshot.Notes = append(snapshot.Notes, n)
	}
	if err := noteRows.Close(); err != nil {
		return snapshot, err
	}
	return snapshot, nil
}

func newer(a, b string) bool {
	return strings.TrimSpace(b) > strings.TrimSpace(a)
}

func mergeSnapshots(local, remote Snapshot) Snapshot {
	merged := Snapshot{Version: 1}
	folders := map[string]SyncFolder{}
	for _, folder := range append(append([]SyncFolder{}, local.Folders...), remote.Folders...) {
		existing, ok := folders[folder.ID]
		if !ok || newer(existing.UpdatedAt, folder.UpdatedAt) {
			folders[folder.ID] = folder
		}
	}
	folderIDs := map[string]bool{}
	for id, folder := range folders {
		folderIDs[id] = true
		merged.Folders = append(merged.Folders, folder)
	}
	for i := range merged.Folders {
		if merged.Folders[i].ParentID != "" && !folderIDs[merged.Folders[i].ParentID] {
			merged.Folders[i].ParentID = ""
		}
	}
	sort.Slice(merged.Folders, func(i, j int) bool { return merged.Folders[i].ID < merged.Folders[j].ID })

	notes := map[string]SyncNote{}
	for _, note := range append(append([]SyncNote{}, local.Notes...), remote.Notes...) {
		existing, ok := notes[note.ID]
		if !ok || newer(existing.UpdatedAt, note.UpdatedAt) {
			notes[note.ID] = note
		}
	}
	noteIDs := map[string]bool{}
	for id := range notes {
		noteIDs[id] = true
	}
	for _, note := range notes {
		if note.FolderID != "" && !folderIDs[note.FolderID] {
			note.FolderID = ""
		}
		if note.ParentID != "" && !noteIDs[note.ParentID] {
			note.ParentID = ""
		}
		merged.Notes = append(merged.Notes, note)
	}
	sort.Slice(merged.Notes, func(i, j int) bool { return merged.Notes[i].ID < merged.Notes[j].ID })
	return merged
}

func (s *Service) applyLocal(ctx context.Context, snapshot Snapshot) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, folder := range snapshot.Folders {
		_, err := tx.ExecContext(ctx, `INSERT INTO note_folders
			(id, parent_folder_id, name, sort_order, created_at, updated_at)
			VALUES (?, NULL, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET name = excluded.name, sort_order = excluded.sort_order,
				updated_at = excluded.updated_at`,
			folder.ID, folder.Name, folder.SortOrder, folder.CreatedAt, folder.UpdatedAt)
		if err != nil {
			return err
		}
	}
	for _, folder := range snapshot.Folders {
		if folder.ParentID == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE note_folders SET parent_folder_id = ? WHERE id = ?`, folder.ParentID, folder.ID); err != nil {
			return err
		}
	}
	for _, note := range snapshot.Notes {
		icon := strings.TrimSpace(note.Icon)
		var iconValue any
		if icon != "" {
			iconValue = icon
		}
		var deletedValue any
		if strings.TrimSpace(note.DeletedAt) != "" {
			deletedValue = note.DeletedAt
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO notes
			(id, title, content, icon, parent_id, folder_id, sort_order, created_at, updated_at, deleted_at)
			VALUES (?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET title = excluded.title, content = excluded.content,
				icon = excluded.icon, parent_id = excluded.parent_id, folder_id = excluded.folder_id,
				sort_order = excluded.sort_order, updated_at = excluded.updated_at, deleted_at = excluded.deleted_at`,
			note.ID, note.Title, note.Content, iconValue, note.ParentID, note.FolderID,
			note.SortOrder, note.CreatedAt, note.UpdatedAt, deletedValue)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SyncNow is a manual owner action. It never runs on startup.
func (s *Service) SyncNow(ctx context.Context) (Status, error) {
	if _, err := s.AccessToken(ctx); err != nil {
		s.setError(ctx, err.Error())
		status, _ := s.Status(ctx)
		return status, err
	}
	folderID, err := s.ensureFolder(ctx, "")
	if err != nil {
		s.setError(ctx, err.Error())
		status, _ := s.Status(ctx)
		return status, err
	}
	if err := s.settings.Set(ctx, SettingFolderID, folderID); err != nil {
		status, _ := s.Status(ctx)
		return status, err
	}
	local, err := s.loadLocal(ctx)
	if err != nil {
		s.setError(ctx, err.Error())
		status, _ := s.Status(ctx)
		return status, err
	}
	fileID, remoteBytes, err := s.findSnapshot(ctx, folderID)
	if err != nil {
		s.setError(ctx, err.Error())
		status, _ := s.Status(ctx)
		return status, err
	}
	remote := Snapshot{Version: 1}
	if len(remoteBytes) > 0 {
		if err := json.Unmarshal(remoteBytes, &remote); err != nil {
			message := fmt.Sprintf("the remote Notes backup could not be read: %v", err)
			s.setError(ctx, message)
			status, _ := s.Status(ctx)
			return status, errors.New(message)
		}
	}
	merged := mergeSnapshots(local, remote)
	merged.ExportedAt = s.cfg.Now().UTC().Format(time.RFC3339)
	payload, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		s.setError(ctx, err.Error())
		status, _ := s.Status(ctx)
		return status, err
	}
	if _, err := s.uploadSnapshot(ctx, folderID, fileID, payload); err != nil {
		s.setError(ctx, err.Error())
		status, _ := s.Status(ctx)
		return status, err
	}
	if err := s.applyLocal(ctx, merged); err != nil {
		s.setError(ctx, err.Error())
		status, _ := s.Status(ctx)
		return status, err
	}
	now := s.cfg.Now().UTC().Format(time.RFC3339)
	_ = s.settings.Set(ctx, SettingLastSyncedAt, now)
	_ = s.settings.Set(ctx, SettingLastError, "")
	_ = s.settings.Set(ctx, SettingStatus, "synced")
	return s.Status(ctx)
}

func (s *Service) TestConnection(ctx context.Context) (string, error) {
	if _, err := s.AccessToken(ctx); err != nil {
		return "", err
	}
	email, err := s.ownerEmail(ctx, "")
	if err != nil {
		return "", err
	}
	if email != "" {
		return "Connected to Google Drive as " + email, nil
	}
	return "Connected to Google Drive", nil
}
