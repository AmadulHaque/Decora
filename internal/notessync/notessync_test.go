package notessync

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"decora/internal/settings"
	"decora/internal/store"
)

var fixedNow = time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)

type fakeSecrets struct {
	mu     sync.Mutex
	values map[string]string
}

func newFakeSecrets() *fakeSecrets             { return &fakeSecrets{values: map[string]string{}} }
func secretKey(service, account string) string { return service + "/" + account }
func (f *fakeSecrets) Set(service, account, secret string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.values[secretKey(service, account)] = secret
	return nil
}
func (f *fakeSecrets) Get(service, account string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	value, ok := f.values[secretKey(service, account)]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return value, nil
}
func (f *fakeSecrets) Delete(service, account string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.values, secretKey(service, account))
	return nil
}

type fakeFile struct {
	ID      string
	Name    string
	Parents []string
	Mime    string
	Content []byte
}

type fakeDrive struct {
	mu          sync.Mutex
	requests    []string
	files       map[string]fakeFile
	nextID      int
	tokenCalls  int
	refreshUsed bool
	oauthScope  string
	failNext    bool
}

func newFakeDrive() *fakeDrive { return &fakeDrive{files: map[string]fakeFile{}} }

func (f *fakeDrive) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func (f *fakeDrive) browser(t *testing.T) func(string) error {
	return func(authURL string) error {
		parsed, err := url.Parse(authURL)
		if err != nil {
			return err
		}
		f.mu.Lock()
		f.oauthScope = parsed.Query().Get("scope")
		f.mu.Unlock()
		redirect := parsed.Query().Get("redirect_uri")
		state := parsed.Query().Get("state")
		go func() {
			resp, err := http.Get(redirect + "?code=test-code&state=" + url.QueryEscape(state))
			if err == nil {
				resp.Body.Close()
			}
		}()
		return nil
	}
}

func (f *fakeDrive) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	if r.URL.Path == "/token" {
		f.tokenCalls++
		_ = r.ParseForm()
		if r.Form.Get("grant_type") == "refresh_token" {
			f.refreshUsed = true
		}
		writeJSON(w, map[string]any{
			"access_token":  "access-token",
			"refresh_token": "refresh-token",
			"expires_in":    3600,
			"token_type":    "Bearer",
		})
		return
	}
	if r.Header.Get("Authorization") != "Bearer access-token" {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"missing token"}}`))
		return
	}
	switch {
	case r.URL.Path == "/drive/v3/about" && r.Method == http.MethodGet:
		writeJSON(w, map[string]any{"user": map[string]any{"emailAddress": "owner@example.com"}})
	case r.URL.Path == "/drive/v3/files" && r.Method == http.MethodGet:
		q := r.URL.Query().Get("q")
		files := []map[string]any{}
		for _, file := range f.files {
			if strings.Contains(q, "mimeType = 'application/vnd.google-apps.folder'") {
				if file.Mime == "application/vnd.google-apps.folder" && strings.Contains(q, "name = '"+file.Name+"'") {
					files = append(files, map[string]any{"id": file.ID, "name": file.Name})
				}
				continue
			}
			if file.Name == BackupFileName {
				parentMatch := true
				for _, parent := range file.Parents {
					if strings.Contains(q, "'"+parent+"' in parents") {
						parentMatch = true
					}
				}
				if parentMatch {
					files = append(files, map[string]any{"id": file.ID, "name": file.Name})
				}
			}
		}
		writeJSON(w, map[string]any{"files": files})
	case r.URL.Path == "/drive/v3/files" && r.Method == http.MethodPost:
		var payload struct {
			Name     string   `json:"name"`
			MimeType string   `json:"mimeType"`
			Parents  []string `json:"parents"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		f.nextID++
		id := "folder-" + string(rune('0'+f.nextID))
		f.files[id] = fakeFile{ID: id, Name: payload.Name, Mime: payload.MimeType, Parents: payload.Parents}
		writeJSON(w, map[string]any{"id": id})
	case strings.HasPrefix(r.URL.Path, "/upload/drive/v3/files") && r.Method == http.MethodPost:
		mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || !strings.HasPrefix(mediaType, "multipart/") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		reader := multipart.NewReader(r.Body, params["boundary"])
		var metadata struct {
			Name    string   `json:"name"`
			Parents []string `json:"parents"`
			Mime    string   `json:"mimeType"`
		}
		var content []byte
		for {
			part, err := reader.NextPart()
			if err != nil {
				break
			}
			data, _ := io.ReadAll(part)
			if part.FormName() == "" && strings.Contains(part.Header.Get("Content-Type"), "json") {
				if len(content) == 0 {
					_ = json.Unmarshal(data, &metadata)
					content = append(content, 0)
					_ = data
					continue
				}
			}
			// Some multipart implementations don't set FormName; treat first JSON
			// part as metadata and second as media.
			if metadata.Name == "" {
				_ = json.Unmarshal(data, &metadata)
			} else {
				content = data
			}
		}
		if metadata.Name == "" {
			metadata.Name = BackupFileName
		}
		f.nextID++
		id := "file-" + string(rune('0'+f.nextID))
		if metadata.Mime == "application/vnd.google-apps.folder" {
			id = "folder-" + string(rune('0'+f.nextID))
		}
		f.files[id] = fakeFile{ID: id, Name: metadata.Name, Parents: metadata.Parents, Mime: metadata.Mime, Content: content}
		writeJSON(w, map[string]any{"id": id})
	case strings.HasPrefix(r.URL.Path, "/upload/drive/v3/files/") && r.Method == http.MethodPatch:
		id := strings.TrimPrefix(r.URL.Path, "/upload/drive/v3/files/")
		data, _ := io.ReadAll(r.Body)
		file, ok := f.files[id]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		file.Content = data
		f.files[id] = file
		writeJSON(w, map[string]any{"id": id})
	case strings.HasPrefix(r.URL.Path, "/drive/v3/files/") && r.Method == http.MethodGet:
		id := strings.TrimPrefix(r.URL.Path, "/drive/v3/files/")
		file, ok := f.files[id]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(file.Content)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func writeJSON(w http.ResponseWriter, payload any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(payload)
}

type testEnv struct {
	service  *Service
	db       *store.Store
	settings *settings.Service
	secrets  *fakeSecrets
	drive    *fakeDrive
}

func setup(t *testing.T) *testEnv {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	settingsSvc := settings.New(st.DB)
	drive := newFakeDrive()
	server := httptest.NewServer(drive)
	t.Cleanup(server.Close)
	secrets := newFakeSecrets()
	service := New(st.DB, settingsSvc, secrets, Config{
		AuthURL:     server.URL + "/auth",
		TokenURL:    server.URL + "/token",
		DriveURL:    server.URL,
		HTTPClient:  server.Client(),
		OpenBrowser: drive.browser(t),
		Now:         func() time.Time { return fixedNow },
	})
	return &testEnv{service: service, db: st, settings: settingsSvc, secrets: secrets, drive: drive}
}

func (e *testEnv) configure(t *testing.T) {
	t.Helper()
	if _, err := e.service.Configure(context.Background(), "client-id.apps.googleusercontent.com", "client-secret", "Decora Notes"); err != nil {
		t.Fatalf("configure: %v", err)
	}
}

func assertNoSecretsInSettings(t *testing.T, settingsSvc *settings.Service) {
	t.Helper()
	all, err := settingsSvc.All(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range all {
		if strings.Contains(value, "client-secret") || strings.Contains(value, "refresh-token") {
			t.Fatalf("secret leaked into SQLite settings[%s]", key)
		}
	}
}

func TestConfigureStoresSecretOnlyInKeychainAndNeverConnects(t *testing.T) {
	env := setup(t)
	env.configure(t)
	if got := env.secrets.values[secretKey(KeychainService, SecretClientSecret)]; got != "client-secret" {
		t.Fatalf("keychain secret = %q", got)
	}
	assertNoSecretsInSettings(t, env.settings)
	status, err := env.service.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !status.Configured || !status.SecretStored || status.Connected {
		t.Fatalf("unexpected status: %+v", status)
	}
	if status.State != "disconnected" {
		t.Fatalf("state = %q", status.State)
	}
	if env.drive.count() != 0 {
		t.Fatalf("status/config must not contact Google: %v", env.drive.requests)
	}
	if _, err := env.service.Configure(context.Background(), "bad-id", "", "Decora Notes"); err == nil {
		t.Fatal("expected invalid client id error")
	}
}

func TestConnectIsExplicitAndKeychainOnly(t *testing.T) {
	env := setup(t)
	env.configure(t)
	ctx := context.Background()
	if env.drive.count() != 0 {
		t.Fatal("configure must not touch the network")
	}
	status, err := env.service.Connect(ctx)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if !status.Connected {
		t.Fatalf("not connected: %+v", status)
	}
	if status.Email != "owner@example.com" {
		t.Fatalf("email = %q", status.Email)
	}
	if got := env.secrets.values[secretKey(KeychainService, SecretRefreshToken)]; got != "refresh-token" {
		t.Fatalf("refresh token = %q", got)
	}
	assertNoSecretsInSettings(t, env.settings)
	if env.drive.oauthScope != DriveScope {
		t.Fatalf("scope = %q", env.drive.oauthScope)
	}
	if _, err := env.service.Disconnect(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := env.secrets.values[secretKey(KeychainService, SecretRefreshToken)]; ok {
		t.Fatal("refresh token was not removed from keychain")
	}
	after, err := env.service.Status(ctx)
	if err != nil || after.Connected {
		t.Fatalf("after disconnect: %+v, %v", after, err)
	}
}

func TestSyncMergesLocalAndRemoteNotes(t *testing.T) {
	env := setup(t)
	env.configure(t)
	ctx := context.Background()
	if _, err := env.service.Connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}
	if _, err := env.db.DB.ExecContext(ctx, `INSERT INTO note_folders (id, name, sort_order, created_at, updated_at) VALUES ('fold-local', 'Work', 1, '2026-12-18T09:00:00Z', '2026-12-18T09:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.DB.ExecContext(ctx, `INSERT INTO notes (id, title, content, folder_id, sort_order, created_at, updated_at) VALUES ('note-local', 'Local page', 'hello', 'fold-local', 1, '2026-12-18T09:00:00Z', '2026-12-18T09:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	status, err := env.service.SyncNow(ctx)
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if !status.Connected || status.LastSyncedAt == "" {
		t.Fatalf("status after sync = %+v", status)
	}
	assertNoSecretsInSettings(t, env.settings)
	env.drive.mu.Lock()
	var fileID string
	var remote Snapshot
	for id, file := range env.drive.files {
		if file.Name == BackupFileName {
			fileID = id
			if err := json.Unmarshal(file.Content, &remote); err != nil {
				t.Fatalf("remote snapshot: %v", err)
			}
		}
	}
	env.drive.mu.Unlock()
	if fileID == "" {
		t.Fatal("snapshot was not uploaded to Drive")
	}
	if len(remote.Notes) != 1 || remote.Notes[0].ID != "note-local" {
		t.Fatalf("uploaded notes = %+v", remote.Notes)
	}
	remote.Folders = append(remote.Folders, SyncFolder{ID: "fold-remote", Name: "Remote", CreatedAt: "2026-12-18T09:05:00Z", UpdatedAt: "2026-12-18T09:05:00Z"})
	remote.Notes = append(remote.Notes,
		SyncNote{ID: "note-remote", Title: "Remote page", Content: "from drive", FolderID: "fold-remote", CreatedAt: "2026-12-18T09:05:00Z", UpdatedAt: "2026-12-18T09:05:00Z"},
		SyncNote{ID: "note-local", Title: "Remote newer title", Content: "newer", FolderID: "fold-local", CreatedAt: "2026-12-18T09:00:00Z", UpdatedAt: "2026-12-18T09:10:00Z"},
	)
	updated, _ := json.Marshal(remote)
	env.drive.mu.Lock()
	file := env.drive.files[fileID]
	file.Content = updated
	env.drive.files[fileID] = file
	env.drive.mu.Unlock()
	if _, err := env.service.SyncNow(ctx); err != nil {
		t.Fatalf("second sync: %v", err)
	}
	var title string
	if err := env.db.DB.QueryRowContext(ctx, `SELECT title FROM notes WHERE id = 'note-local'`).Scan(&title); err != nil {
		t.Fatal(err)
	}
	if title != "Remote newer title" {
		t.Fatalf("local note was not updated from remote: %q", title)
	}
	var remoteTitle string
	if err := env.db.DB.QueryRowContext(ctx, `SELECT title FROM notes WHERE id = 'note-remote'`).Scan(&remoteTitle); err != nil {
		t.Fatal(err)
	}
	if remoteTitle != "Remote page" {
		t.Fatalf("remote note was not applied: %q", remoteTitle)
	}
	assertNoSecretsInSettings(t, env.settings)
}

func TestSyncNowRequiresConnection(t *testing.T) {
	env := setup(t)
	env.configure(t)
	if _, err := env.service.SyncNow(context.Background()); err == nil {
		t.Fatal("expected sync to fail without a connection")
	}
	status, _ := env.service.Status(context.Background())
	if status.Connected {
		t.Fatal("sync must not connect automatically")
	}
	if env.drive.refreshUsed {
		t.Fatal("sync without connection must not refresh a token")
	}
	if _, err := env.service.TestConnection(context.Background()); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("test connection error = %v", err)
	}
}
