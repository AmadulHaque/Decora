package databases_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"

	"decora/internal/databases"
	"decora/internal/store"
)

type fakeSecrets struct{ values map[string]string }

func newFakeSecrets() *fakeSecrets    { return &fakeSecrets{values: map[string]string{}} }
func key(service, user string) string { return service + "/" + user }
func (f *fakeSecrets) Set(service, user, secret string) error {
	f.values[key(service, user)] = secret
	return nil
}
func (f *fakeSecrets) Get(service, user string) (string, error) {
	v, ok := f.values[key(service, user)]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}
func (f *fakeSecrets) Delete(service, user string) error {
	if _, ok := f.values[key(service, user)]; !ok {
		return keyring.ErrNotFound
	}
	delete(f.values, key(service, user))
	return nil
}
func newServiceWithSecrets(t *testing.T) (*databases.Service, *sql.DB, *fakeSecrets, func()) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	secrets := newFakeSecrets()
	return databases.NewWithSecrets(st.DB, secrets), st.DB, secrets, func() { _ = st.Close() }
}

func newService(t *testing.T) (*databases.Service, func()) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return databases.New(st.DB), func() { _ = st.Close() }
}

func TestDatabaseDefaultsAndEngines(t *testing.T) {
	svc, closeStore := newService(t)
	defer closeStore()
	ctx := context.Background()

	pg, err := svc.Create(ctx, databases.Input{Name: "PG", Engine: "postgresql", Host: "localhost", Username: "app", DatabaseName: "db"})
	if err != nil {
		t.Fatalf("postgres create: %v", err)
	}
	if pg.Port != 5432 {
		t.Errorf("postgres port = %d, want 5432", pg.Port)
	}

	my, err := svc.Create(ctx, databases.Input{Name: "MY", Engine: "mysql", Host: "localhost", Username: "root", DatabaseName: "db"})
	if err != nil {
		t.Fatalf("mysql create: %v", err)
	}
	if my.Port != 3306 {
		t.Errorf("mysql port = %d, want 3306", my.Port)
	}

	if _, err := svc.Create(ctx, databases.Input{Name: "SQL", Engine: "sqlite"}); err == nil {
		t.Error("expected sqlite without file path to fail")
	}

	sq, err := svc.Create(ctx, databases.Input{Name: "SQL", Engine: "sqlite", FilePath: "/tmp/a.db"})
	if err != nil {
		t.Fatalf("sqlite create: %v", err)
	}
	if sq.Host != "" || sq.Port != 0 {
		t.Errorf("sqlite connection = %q:%d, want empty:0", sq.Host, sq.Port)
	}
}

func TestDatabaseSecretRetentionUsesKeychainOnly(t *testing.T) {
	svc, raw, secrets, closeStore := newServiceWithSecrets(t)
	defer closeStore()
	ctx := context.Background()

	created, err := svc.Create(ctx, databases.Input{
		Name: "PG", Engine: "postgresql", Host: "localhost", Username: "app",
		DatabaseName: "db", Password: "hunter2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !created.HasSecret {
		t.Error("HasSecret = false, want true")
	}
	if secrets.values[key("decora.databases", created.ID)] != "hunter2" {
		t.Fatalf("keychain secret = %q, want hunter2", secrets.values[key("decora.databases", created.ID)])
	}
	var stored sql.NullString
	if err := raw.QueryRow(`SELECT password FROM databases WHERE id = ?`, created.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored.Valid && stored.String != "" {
		t.Errorf("plaintext password stored in SQLite: %q", stored.String)
	}
	if _, err := svc.Update(ctx, created.ID, databases.Input{
		Name: "PG", Engine: "postgresql", Host: "localhost", Username: "app", DatabaseName: "db",
	}); err != nil {
		t.Fatal(err)
	}
	creds, err := svc.Credentials(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if creds.Password != "hunter2" {
		t.Errorf("password = %q, want hunter2", creds.Password)
	}
	if err := svc.Delete(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := secrets.values[key("decora.databases", created.ID)]; ok {
		t.Error("keychain secret was not deleted with the connection")
	}
}

func TestDatabaseMigrateLegacyPlaintextSecrets(t *testing.T) {
	svc, raw, secrets, closeStore := newServiceWithSecrets(t)
	defer closeStore()
	ctx := context.Background()
	now := "2026-01-01T00:00:00Z"
	if _, err := raw.Exec(`INSERT INTO databases
		(id,name,engine,host,port,username,password,database_name,sort_order,created_at,updated_at)
		VALUES ('legacy-1','Legacy','postgresql','localhost',5432,'app','old-secret','appdb',1,?,?)`, now, now); err != nil {
		t.Fatal(err)
	}
	migrated, err := svc.MigrateSecrets(ctx)
	if err != nil || migrated != 1 {
		t.Fatalf("migrate = %d, err = %v", migrated, err)
	}
	var stored sql.NullString
	var hasSecret int
	if err := raw.QueryRow(`SELECT password, has_secret FROM databases WHERE id='legacy-1'`).Scan(&stored, &hasSecret); err != nil {
		t.Fatal(err)
	}
	if stored.Valid && stored.String != "" || hasSecret != 1 {
		t.Errorf("legacy row still has plaintext or missing flag: %q has_secret=%d", stored.String, hasSecret)
	}
	creds, err := svc.Credentials(ctx, "legacy-1")
	if err != nil || creds.Password != "old-secret" {
		t.Fatalf("credentials = %+v err=%v", creds, err)
	}
	if secrets.values[key("decora.databases", "legacy-1")] != "old-secret" {
		t.Fatal("secret not migrated to keychain")
	}
	if migrated, err := svc.MigrateSecrets(ctx); err != nil || migrated != 0 {
		t.Fatalf("second migrate = %d, err = %v", migrated, err)
	}
}

func TestDraftCredentialsKeepsExistingPasswordAndReadOnly(t *testing.T) {
	svc, _, _, closeStore := newServiceWithSecrets(t)
	defer closeStore()
	ctx := context.Background()
	created, err := svc.Create(ctx, databases.Input{Name: "PG", Engine: "postgresql", Host: "localhost", Username: "app", DatabaseName: "db", Password: "pw", ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if !created.ReadOnly {
		t.Fatal("ReadOnly not saved")
	}
	creds, err := svc.DraftCredentials(ctx, created.ID, databases.Input{Name: "PG", Engine: "postgresql", Host: "newhost", Username: "app", DatabaseName: "db", ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if creds.Password != "pw" || creds.Host != "newhost" || !creds.ReadOnly {
		t.Fatalf("draft creds = %+v", creds)
	}
}
