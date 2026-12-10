package databases_test

import (
	"context"
	"path/filepath"
	"testing"

	"daystack/internal/databases"
	"daystack/internal/store"
)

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

func TestDatabaseSecretRetention(t *testing.T) {
	svc, closeStore := newService(t)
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
}
