package finsync

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/zalando/go-keyring"

	"decora/internal/keymigrate"
	"decora/internal/settings"
)

// Service owns the Google OAuth session, the Sheets client and the finance
// sync engine. Secrets live only in the OS keychain.
type Service struct {
	db       *sql.DB
	settings *settings.Service
	secrets  SecretStore
	cfg      Config

	schemaErr error

	tokenMu      sync.Mutex
	accessToken  string
	accessExpiry time.Time

	runMu     sync.Mutex
	stateMu   sync.Mutex
	lastError string
	offline   bool

	stopCh  chan struct{}
	started bool
}

func New(db *sql.DB, settingsSvc *settings.Service, secrets SecretStore, cfg Config) *Service {
	if cfg.AuthURL == "" {
		cfg.AuthURL = DefaultAuthURL
	}
	if cfg.TokenURL == "" {
		cfg.TokenURL = DefaultTokenURL
	}
	if cfg.SheetsBaseURL == "" {
		cfg.SheetsBaseURL = DefaultSheetsBaseURL
	}
	if cfg.DriveBaseURL == "" {
		cfg.DriveBaseURL = DefaultDriveBaseURL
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
	if cfg.Sleep == nil {
		cfg.Sleep = time.Sleep
	}
	service := &Service{
		db:       db,
		settings: settingsSvc,
		secrets:  secrets,
		cfg:      cfg,
		stopCh:   make(chan struct{}),
	}
	service.schemaErr = service.ensureSchema()
	return service
}

func NewWithKeychain(db *sql.DB, settingsSvc *settings.Service, cfg Config) *Service {
	return New(db, settingsSvc, keyringStore{}, cfg)
}

// getSecret reads the new keychain entry and, before the one-time migration
// marker is set, migrates a missing entry from the legacy Daystack service.
func (s *Service) getSecret(account string) (string, error) {
	if s.secrets == nil {
		return "", errors.New("secure storage is unavailable")
	}
	if keymigrate.IsMigrated(s.db, KeychainService) {
		return s.secrets.Get(KeychainService, account)
	}
	value, found, err := keymigrate.Ensure(s.secrets, legacyKeychainService, KeychainService, account)
	if err != nil {
		return "", err
	}
	if !found {
		return "", keyring.ErrNotFound
	}
	return value, nil
}

// MigrateSecrets copies Google OAuth secrets from the legacy Daystack keychain
// service to Decora, verifies read-back, and never deletes the old entries.
func (s *Service) MigrateSecrets(ctx context.Context) error {
	if s.db == nil {
		return nil
	}
	if keymigrate.IsMigrated(s.db, KeychainService) {
		return nil
	}
	for _, account := range []string{SecretClientSecret, SecretRefreshToken} {
		if _, _, err := keymigrate.Ensure(s.secrets, legacyKeychainService, KeychainService, account); err != nil {
			return fmt.Errorf("could not migrate finance credentials to the OS keychain: %w", err)
		}
	}
	return keymigrate.MarkMigrated(s.db, KeychainService)
}

func (s *Service) IsConfigured() bool {
	_, _, err := s.clientCredentials(context.Background())
	return err == nil
}

func (s *Service) clientCredentials(ctx context.Context) (string, string, error) {
	id, ok, err := s.settings.Get(ctx, SettingClientID)
	if err != nil {
		return "", "", err
	}
	if !ok || strings.TrimSpace(id) == "" {
		return "", "", ErrClientNotConfigured
	}
	secret, err := s.getSecret(SecretClientSecret)
	if err != nil {
		if keymigrate.IsNotFound(err) {
			return "", "", ErrClientNotConfigured
		}
		return "", "", fmt.Errorf("could not read the Google OAuth client secret from the OS keychain: %w", err)
	}
	if strings.TrimSpace(secret) == "" {
		return "", "", ErrClientNotConfigured
	}
	return strings.TrimSpace(id), secret, nil
}

// oauthConnect runs the installed-app OAuth flow: loopback redirect, PKCE S256,
// and a refresh token stored only in the OS keychain.
func (s *Service) oauthConnect(ctx context.Context) (Connection, error) {
	clientID, clientSecret, err := s.clientCredentials(ctx)
	if err != nil {
		return Connection{}, err
	}
	verifier, challenge, err := newPKCE()
	if err != nil {
		return Connection{}, err
	}
	state, err := randomToken(32)
	if err != nil {
		return Connection{}, err
	}

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return Connection{}, fmt.Errorf("start google callback listener: %w", err)
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	redirectURI := fmt.Sprintf("http://127.0.0.1:%d/oauth2callback", port)

	query := url.Values{}
	query.Set("client_id", clientID)
	query.Set("redirect_uri", redirectURI)
	query.Set("response_type", "code")
	query.Set("scope", DriveFileScope)
	query.Set("state", state)
	query.Set("code_challenge", challenge)
	query.Set("code_challenge_method", "S256")
	query.Set("access_type", "offline")
	query.Set("prompt", "consent")
	authURL := s.cfg.AuthURL + "?" + query.Encode()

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
	go func() {
		_ = server.Serve(listener)
	}()
	defer server.Close()

	if err := s.cfg.OpenBrowser(authURL); err != nil {
		return Connection{}, fmt.Errorf("open the browser: %w", err)
	}

	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	var code string
	select {
	case result := <-results:
		if result.err != "" {
			return Connection{}, fmt.Errorf("google_sign_in_denied: %s", result.err)
		}
		if result.state != state {
			return Connection{}, errors.New("google_sign_in_state_mismatch")
		}
		code = result.code
	case <-waitCtx.Done():
		return Connection{}, errors.New("google_sign_in_timeout")
	}

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("code_verifier", verifier)
	token, err := s.tokenRequest(ctx, clientID, clientSecret, form)
	if err != nil {
		return Connection{}, err
	}
	if token.RefreshToken == "" {
		return Connection{}, errors.New("google_no_refresh_token: remove Decora from your Google account access and try again")
	}
	if err := s.secrets.Set(KeychainService, SecretRefreshToken, token.RefreshToken); err != nil {
		return Connection{}, fmt.Errorf("store the Google refresh token in the OS keychain: %w", err)
	}
	s.setAccess(token.AccessToken, token.ExpiresIn)
	return Connection{}, nil
}

func (s *Service) RefreshTokenStored() bool {
	_, err := s.getSecret(SecretRefreshToken)
	return err == nil
}

func (s *Service) Disconnect() error {
	s.invalidateAccess()
	if s.secrets == nil {
		return errors.New("secure storage is unavailable")
	}
	err := s.secrets.Delete(KeychainService, SecretRefreshToken)
	if err != nil && !keymigrate.IsNotFound(err) {
		return fmt.Errorf("could not remove the Google refresh token from the OS keychain: %w", err)
	}
	if s.db != nil {
		if err := keymigrate.MarkMigrated(s.db, KeychainService); err != nil {
			return err
		}
	}
	return nil
}

type callbackResult struct {
	code  string
	state string
	err   string
}

type tokenResponse struct {
	AccessToken      string `json:"access_token"`
	RefreshToken     string `json:"refresh_token"`
	ExpiresIn        int64  `json:"expires_in"`
	Scope            string `json:"scope"`
	TokenType        string `json:"token_type"`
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
		return tokenResponse{}, &APIError{Status: response.StatusCode, Code: token.Error, Message: message}
	}
	if token.AccessToken == "" {
		return tokenResponse{}, errors.New("google token response did not include an access token")
	}
	return token, nil
}

// AccessToken returns a cached access token or refreshes it with the keychain
// refresh token and the settings client id.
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
		if keymigrate.IsNotFound(err) {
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

func (s *Service) setAccess(token string, expiresIn int64) {
	s.tokenMu.Lock()
	defer s.tokenMu.Unlock()
	if expiresIn <= 0 {
		expiresIn = 3600
	}
	s.accessToken = token
	s.accessExpiry = s.cfg.Now().Add(time.Duration(expiresIn)*time.Second - time.Minute)
}

func (s *Service) invalidateAccess() {
	s.tokenMu.Lock()
	defer s.tokenMu.Unlock()
	s.accessToken = ""
	s.accessExpiry = time.Time{}
}

func newPKCE() (string, string, error) {
	verifier, err := randomToken(64)
	if err != nil {
		return "", "", err
	}
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:]), nil
}

func randomToken(bytes int) (string, error) {
	buffer := make([]byte, bytes)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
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

type keyringStore struct{}

func (keyringStore) Set(service, user, secret string) error {
	return keyring.Set(service, user, secret)
}

func (keyringStore) Get(service, user string) (string, error) {
	return keyring.Get(service, user)
}

func (keyringStore) Delete(service, user string) error {
	return keyring.Delete(service, user)
}
