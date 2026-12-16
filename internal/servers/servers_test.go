package servers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"decora/internal/servers"
	"decora/internal/store"
)

type fakeSecrets struct {
	values map[string]string
	getErr error
}

func newFakeSecrets() *fakeSecrets {
	return &fakeSecrets{values: map[string]string{}}
}

func (f *fakeSecrets) key(service, user string) string {
	return service + "\x00" + user
}

func (f *fakeSecrets) Set(service, user, secret string) error {
	f.values[f.key(service, user)] = secret
	return nil
}

func (f *fakeSecrets) Get(service, user string) (string, error) {
	if f.getErr != nil {
		return "", f.getErr
	}
	value, ok := f.values[f.key(service, user)]
	if !ok {
		return "", fmt.Errorf("secret not found")
	}
	return value, nil
}

func (f *fakeSecrets) Delete(service, user string) error {
	delete(f.values, f.key(service, user))
	return nil
}

func newService(t *testing.T) (*servers.Service, *store.Store, *fakeSecrets, func()) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	secrets := newFakeSecrets()
	return servers.NewWithSecrets(st.DB, secrets), st, secrets, func() { _ = st.Close() }
}

func TestServerLifecycleAndSecrets(t *testing.T) {
	svc, st, secrets, closeStore := newService(t)
	defer closeStore()
	ctx := context.Background()

	created, err := svc.Create(ctx, servers.Input{
		Name: "Prod", Host: "10.0.0.1", Port: 22, Username: "root",
		AuthType: "password", Password: "s3cret", GroupName: "Production",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if !created.HasSecret {
		t.Error("HasSecret = false, want true for password auth")
	}
	encoded, _ := json.Marshal(created)
	if strings.Contains(string(encoded), "s3cret") {
		t.Error("password leaked in the public JSON")
	}
	var password, passphrase string
	if err := st.DB.QueryRow(`SELECT COALESCE(password,''), COALESCE(key_passphrase,'')
		FROM servers WHERE id = ?`, created.ID).Scan(&password, &passphrase); err != nil {
		t.Fatal(err)
	}
	if password != "" || passphrase != "" {
		t.Errorf("plaintext secret left in SQLite: %q / %q", password, passphrase)
	}
	if len(secrets.values) != 1 {
		t.Errorf("keychain entries = %d, want 1", len(secrets.values))
	}

	// Updating without a password keeps the stored secret.
	updated, err := svc.Update(ctx, created.ID, servers.Input{
		Name: "Prod 2", Host: "10.0.0.1", Port: 2222, Username: "root",
		AuthType: "password",
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if !updated.HasSecret {
		t.Error("HasSecret=false after update without password, want true")
	}

	creds, err := svc.Credentials(ctx, created.ID)
	if err != nil {
		t.Fatalf("credentials: %v", err)
	}
	if creds.Password != "s3cret" {
		t.Errorf("password = %q, want s3cret", creds.Password)
	}

	if err := svc.Delete(ctx, created.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if len(secrets.values) != 0 {
		t.Errorf("keychain entries after delete = %d, want 0", len(secrets.values))
	}
	list, err := svc.List(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 0 {
		t.Errorf("servers after delete = %d, want 0", len(list))
	}
}

func TestMigratePlaintextSecretsToKeychain(t *testing.T) {
	svc, st, secrets, closeStore := newService(t)
	defer closeStore()
	ctx := context.Background()
	now := "2026-12-11T00:00:00Z"

	if _, err := st.DB.Exec(`INSERT INTO servers
		(id, name, host, port, username, auth_type, password, sort_order, created_at, updated_at)
		VALUES ('legacy', 'Legacy', 'host', 22, 'root', 'password', 'legacy-secret', 0, ?, ?)`,
		now, now); err != nil {
		t.Fatal(err)
	}
	if err := svc.MigrateSecrets(ctx); err != nil {
		t.Fatal(err)
	}
	var password string
	var hasSecret int
	if err := st.DB.QueryRow(`SELECT COALESCE(password,''), has_secret FROM servers WHERE id='legacy'`).
		Scan(&password, &hasSecret); err != nil {
		t.Fatal(err)
	}
	if password != "" {
		t.Errorf("plaintext password remains: %q", password)
	}
	if hasSecret != 1 {
		t.Errorf("has_secret = %d, want 1", hasSecret)
	}
	creds, err := svc.Credentials(ctx, "legacy")
	if err != nil {
		t.Fatal(err)
	}
	if creds.Password != "legacy-secret" {
		t.Errorf("credentials password = %q", creds.Password)
	}
	if len(secrets.values) != 1 {
		t.Errorf("keychain entries = %d, want 1", len(secrets.values))
	}
}

func TestAgentAuthAndValidation(t *testing.T) {
	svc, _, _, closeStore := newService(t)
	defer closeStore()
	ctx := context.Background()

	if _, err := svc.Create(ctx, servers.Input{
		Name: "x", Host: "h", Port: 22, Username: "u", AuthType: "key",
	}); err == nil {
		t.Error("expected key auth without key path to fail")
	}
	if _, err := svc.Create(ctx, servers.Input{
		Name: "x", Host: "h", Port: 22, Username: "u", AuthType: "password",
	}); err == nil {
		t.Error("expected password auth without a password to fail")
	}
	agent, err := svc.Create(ctx, servers.Input{
		Name: "Agent", Host: "h", Port: 22, Username: "u",
		AuthType: "key", UseAgent: true,
	})
	if err != nil {
		t.Fatalf("agent auth create: %v", err)
	}
	if !agent.UseAgent || agent.HasSecret {
		t.Errorf("agent server = %+v", agent)
	}
	creds, err := svc.Credentials(ctx, agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !creds.UseAgent {
		t.Error("credentials did not preserve UseAgent")
	}
}

func TestKeychainMigrationIntegration(t *testing.T) {
	if os.Getenv("DECORA_KEYCHAIN_TEST") != "1" {
		t.Skip("set DECORA_KEYCHAIN_TEST=1 to exercise the real OS keychain")
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = keyring.Delete("decora.servers", "server:keychain-integration:password")
		_ = st.Close()
	})
	svc := servers.New(st.DB)
	ctx := context.Background()
	now := "2026-12-11T00:00:00Z"
	if _, err := st.DB.Exec(`INSERT INTO servers
		(id, name, host, port, username, auth_type, password, sort_order, created_at, updated_at)
		VALUES ('keychain-integration', 'Throwaway', '127.0.0.1', 22, 'root', 'password',
		'throwaway-secret', 0, ?, ?)`, now, now); err != nil {
		t.Fatal(err)
	}
	if err := svc.MigrateSecrets(ctx); err != nil {
		t.Fatal(err)
	}
	var password string
	if err := st.DB.QueryRow(`SELECT COALESCE(password,'') FROM servers WHERE id='keychain-integration'`).
		Scan(&password); err != nil {
		t.Fatal(err)
	}
	if password != "" {
		t.Fatalf("plaintext password remains: %q", password)
	}
	creds, err := svc.Credentials(ctx, "keychain-integration")
	if err != nil {
		t.Fatal(err)
	}
	if creds.Password != "throwaway-secret" {
		t.Fatalf("credentials password = %q", creds.Password)
	}
	if err := svc.Delete(ctx, "keychain-integration"); err != nil {
		t.Fatal(err)
	}
	if _, err := keyring.Get("decora.servers", "server:keychain-integration:password"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("keychain entry after delete: %v", err)
	}
}

func TestDeleteServerPersistsAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	secrets := newFakeSecrets()
	svc := servers.NewWithSecrets(st.DB, secrets)
	created, err := svc.Create(ctx, servers.Input{
		Name: "DELETE-TEST", Host: "127.0.0.1", Port: 22,
		Username: "test", AuthType: "password", Password: "throwaway",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	list, err := servers.NewWithSecrets(reopened.DB, secrets).List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Errorf("server came back after reopen: %+v", list)
	}
}

func TestServerValidationAndReorder(t *testing.T) {
	svc, _, _, closeStore := newService(t)
	defer closeStore()
	ctx := context.Background()

	a, err := svc.Create(ctx, servers.Input{Name: "A", Host: "a", Port: 22, Username: "u", AuthType: "key", KeyPath: "~/.ssh/id_ed25519"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.Create(ctx, servers.Input{Name: "B", Host: "b", Port: 22, Username: "u", AuthType: "key", KeyPath: "~/.ssh/id_ed25519"})
	if err != nil {
		t.Fatal(err)
	}

	if err := svc.Reorder(ctx, []string{b.ID, a.ID}); err != nil {
		t.Fatalf("reorder: %v", err)
	}
	list, err := svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if list[0].ID != b.ID {
		t.Errorf("first server = %s, want %s", list[0].ID, b.ID)
	}
}

func TestLegacyKeychainSecretMigratesAndNeverResurrects(t *testing.T) {
	svc, _, secrets, closeStore := newService(t)
	defer closeStore()
	ctx := context.Background()
	created, err := svc.Create(ctx, servers.Input{
		Name: "Legacy", Host: "127.0.0.1", Port: 22, Username: "root",
		AuthType: "password", Password: "legacy-secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	newKey := secrets.key("decora.servers", "server:"+created.ID+":password")
	oldKey := secrets.key("daystack.servers", "server:"+created.ID+":password")
	secrets.values[oldKey] = secrets.values[newKey]
	delete(secrets.values, newKey)

	if err := svc.MigrateSecrets(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if got := secrets.values[newKey]; got != "legacy-secret" {
		t.Fatalf("new keychain entry = %q", got)
	}
	if got := secrets.values[oldKey]; got != "legacy-secret" {
		t.Fatalf("legacy keychain entry was changed/removed: %q", got)
	}
	if err := svc.MigrateSecrets(ctx); err != nil {
		t.Fatalf("idempotent migrate: %v", err)
	}
	creds, err := svc.Credentials(ctx, created.ID)
	if err != nil || creds.Password != "legacy-secret" {
		t.Fatalf("credentials = %+v, err = %v", creds, err)
	}

	// After the one-time migration, an intentionally removed new entry must not
	// be resurrected from the untouched legacy entry.
	delete(secrets.values, newKey)
	creds, err = svc.Credentials(ctx, created.ID)
	if err != nil {
		t.Fatalf("credentials after removal: %v", err)
	}
	if creds.Password != "" {
		t.Fatalf("legacy secret was resurrected: %q", creds.Password)
	}
	if _, ok := secrets.values[oldKey]; !ok {
		t.Fatal("legacy entry was deleted")
	}
}

func TestKeychainDeniedFailsClosedWithoutSQLitePlaintext(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	secrets := newFakeSecrets()
	secrets.getErr = errors.New("keychain access denied")
	svc := servers.NewWithSecrets(st.DB, secrets)
	ctx := context.Background()
	now := "2026-12-11T00:00:00Z"
	if _, err := st.DB.Exec(`INSERT INTO servers
		(id, name, host, port, username, auth_type, password, key_passphrase,
		 has_secret, sort_order, created_at, updated_at)
		VALUES ('denied', 'Prod', 'host', 22, 'root', 'password', NULL, NULL, 1, 0, ?, ?)`,
		now, now); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Credentials(ctx, "denied")
	if err == nil || !strings.Contains(err.Error(), "keychain access denied") {
		t.Fatalf("expected fail-closed keychain error, got %v", err)
	}
	var password, passphrase string
	if err := st.DB.QueryRow(`SELECT COALESCE(password,''), COALESCE(key_passphrase,'')
		FROM servers WHERE id = 'denied'`).Scan(&password, &passphrase); err != nil {
		t.Fatal(err)
	}
	if password != "" || passphrase != "" {
		t.Fatalf("secret written to SQLite: password=%q passphrase=%q", password, passphrase)
	}
}
