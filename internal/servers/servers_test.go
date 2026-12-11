package servers_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"daystack/internal/servers"
	"daystack/internal/store"
)

func newService(t *testing.T) (*servers.Service, func()) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return servers.New(st.DB), func() { _ = st.Close() }
}

func TestServerLifecycleAndSecrets(t *testing.T) {
	svc, closeStore := newService(t)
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
	list, err := svc.List(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 0 {
		t.Errorf("servers after delete = %d, want 0", len(list))
	}
}

func TestDeleteServerPersistsAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	svc := servers.New(st.DB)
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
	list, err := servers.New(reopened.DB).List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Errorf("server came back after reopen: %+v", list)
	}
}

func TestServerValidationAndReorder(t *testing.T) {
	svc, closeStore := newService(t)
	defer closeStore()
	ctx := context.Background()

	if _, err := svc.Create(ctx, servers.Input{Name: "x", Host: "h", Port: 22, Username: "u", AuthType: "key"}); err == nil {
		t.Error("expected key auth without key path to fail")
	}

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
