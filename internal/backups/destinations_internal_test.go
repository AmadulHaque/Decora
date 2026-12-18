package backups

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type memSecretStore struct {
	mu    sync.Mutex
	items map[string]string
}

func (m *memSecretStore) key(service, account string) string { return service + "|" + account }
func (m *memSecretStore) Set(service, account, secret string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.items == nil {
		m.items = map[string]string{}
	}
	m.items[m.key(service, account)] = secret
	return nil
}
func (m *memSecretStore) Get(service, account string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	value, ok := m.items[m.key(service, account)]
	if !ok {
		return "", os.ErrNotExist
	}
	return value, nil
}
func (m *memSecretStore) Delete(service, account string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.items, m.key(service, account))
	return nil
}

func writeTempBackup(t *testing.T, data string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "backup.tar.gz")
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestS3UploadDownloadDeleteWithKeychainCredentials(t *testing.T) {
	content := "s3-backup-content"
	var mu sync.Mutex
	var methods, paths, auths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		methods = append(methods, r.Method)
		paths = append(paths, r.URL.Path)
		auths = append(auths, r.Header.Get("Authorization"))
		mu.Unlock()
		switch r.Method {
		case http.MethodPut:
			_, _ = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			_, _ = w.Write([]byte(content))
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()
	secrets := &memSecretStore{}
	_ = secrets.Set(DestinationKeychainService, destinationAccount("job-1", "s3_access_key_id"), "AKIA-TEST")
	_ = secrets.Set(DestinationKeychainService, destinationAccount("job-1", "s3_secret_access_key"), "secret-test-value")
	svc := &Service{
		cfg: Config{
			HTTPClient: server.Client(),
		},
		secrets: secrets,
		now:     func() time.Time { return time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC) },
	}
	job := Job{
		ID: "job-1", Destination: DestinationS3,
		S3Endpoint: server.URL, S3Region: "us-east-1", S3Bucket: "my-bucket", S3Prefix: "decora/backups",
	}
	file := writeTempBackup(t, content)
	detail, err := svc.uploadS3(context.Background(), job, file, "backup.tar.gz")
	if err != nil {
		t.Fatalf("uploadS3: %v", err)
	}
	if detail != "s3://my-bucket/decora/backups/backup.tar.gz" {
		t.Errorf("detail = %q", detail)
	}
	if len(auths) == 0 || !strings.HasPrefix(auths[0], "AWS4-HMAC-SHA256 Credential=AKIA-TEST/") {
		t.Errorf("authorization header = %q", auths)
	}
	if len(paths) == 0 || paths[0] != "/my-bucket/decora/backups/backup.tar.gz" {
		t.Errorf("upload path = %q", paths)
	}
	if strings.Contains(strings.Join(auths, " "), "secret-test-value") {
		t.Fatal("secret access key leaked into request headers")
	}

	out := filepath.Join(t.TempDir(), "downloaded.bin")
	size, err := svc.downloadS3Object(context.Background(), job, detail, out)
	if err != nil {
		t.Fatalf("downloadS3Object: %v", err)
	}
	if size != int64(len(content)) {
		t.Errorf("downloaded size = %d", size)
	}
	got, _ := os.ReadFile(out)
	if string(got) != content {
		t.Errorf("downloaded content = %q", got)
	}
	if err := svc.deleteDestinationObject(context.Background(), job, DestinationS3, detail); err != nil {
		t.Fatalf("deleteDestinationObject: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(methods) != 3 || methods[0] != http.MethodPut || methods[1] != http.MethodGet || methods[2] != http.MethodDelete {
		t.Errorf("methods = %v", methods)
	}
}

func googleServiceAccountForTest(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	pemKey := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	payload, _ := json.Marshal(map[string]string{
		"client_email": "backup@example.iam.gserviceaccount.com",
		"private_key":  string(pemKey),
	})
	return string(payload)
}

func TestGoogleDriveUploadDownloadDeleteWithKeychainCredentials(t *testing.T) {
	content := "google-drive-backup-content"
	var mu sync.Mutex
	var calls []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls = append(calls, r.Method+" "+r.URL.Path)
		mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/token":
			_ = r.ParseForm()
			if r.Form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" || r.Form.Get("assertion") == "" {
				t.Errorf("bad token form: %v", r.Form)
			}
			_, _ = w.Write([]byte(`{"access_token":"drive-token"}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/upload/drive/v3/files"):
			if r.Header.Get("Authorization") != "Bearer drive-token" {
				t.Errorf("upload auth = %q", r.Header.Get("Authorization"))
			}
			body, _ := io.ReadAll(r.Body)
			text := string(body)
			if !strings.Contains(text, "folder-123") || !strings.Contains(text, content) {
				t.Errorf("upload body missing folder or content")
			}
			_, _ = w.Write([]byte(`{"id":"file-123","webViewLink":"https://drive.google.com/file/d/file-123/view"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/drive/v3/files/file-123":
			if r.Header.Get("Authorization") != "Bearer drive-token" {
				t.Errorf("download auth = %q", r.Header.Get("Authorization"))
			}
			_, _ = w.Write([]byte(content))
		case r.Method == http.MethodDelete && r.URL.Path == "/drive/v3/files/file-123":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	secrets := &memSecretStore{}
	_ = secrets.Set(DestinationKeychainService, destinationAccount("job-2", "gdrive_service_account"), googleServiceAccountForTest(t))
	svc := &Service{
		cfg: Config{
			HTTPClient:         server.Client(),
			GoogleTokenURL:     server.URL + "/token",
			GoogleDriveBaseURL: server.URL,
		},
		secrets: secrets,
		now:     func() time.Time { return time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC) },
	}
	job := Job{ID: "job-2", Destination: DestinationGoogleDrive, GDriveFolderID: "folder-123"}
	file := writeTempBackup(t, content)
	detail, err := svc.uploadGoogleDrive(context.Background(), job, file, "backup.tar.gz")
	if err != nil {
		t.Fatalf("uploadGoogleDrive: %v", err)
	}
	if detail != "https://drive.google.com/file/d/file-123/view" {
		t.Errorf("detail = %q", detail)
	}
	out := filepath.Join(t.TempDir(), "drive-download.bin")
	if _, err := svc.downloadGoogleDriveFile(context.Background(), job, detail, out); err != nil {
		t.Fatalf("downloadGoogleDriveFile: %v", err)
	}
	got, _ := os.ReadFile(out)
	if string(got) != content {
		t.Errorf("downloaded content = %q", got)
	}
	if err := svc.deleteGoogleDriveFile(context.Background(), job, detail); err != nil {
		t.Fatalf("deleteGoogleDriveFile: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 6 {
		t.Errorf("calls = %v", calls)
	}
}
