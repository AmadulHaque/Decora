package sshkeys_test

import (
	"context"
	"testing"
)

func TestKeySourceSaveList(t *testing.T) {
	svc, st, _ := newService(t)
	ctx := context.Background()
	if _, err := st.DB.Exec(`INSERT INTO servers
		(id, name, host, port, username, auth_type, created_at, updated_at)
		VALUES ('srv-1', 'Prod', 'example.com', 22, 'deploy', 'key', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatalf("insert server: %v", err)
	}

	saved, err := svc.SaveSource(ctx, "srv-1", "deploy", "/home/deploy/.ssh")
	if err != nil {
		t.Fatalf("save source: %v", err)
	}
	if saved.Username != "deploy" || saved.Folder != "/home/deploy/.ssh" {
		t.Fatalf("saved = %+v", saved)
	}
	if _, err := svc.SaveSource(ctx, "srv-1", "deploy", "/srv/keys/.ssh"); err != nil {
		t.Fatalf("update source: %v", err)
	}
	if _, err := svc.SaveSource(ctx, "srv-1", "root", "/root/.ssh"); err != nil {
		t.Fatalf("save root source: %v", err)
	}

	list, err := svc.ListSources(ctx, "srv-1")
	if err != nil {
		t.Fatalf("list sources: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("sources = %+v", list)
	}
	byUser := map[string]string{}
	for _, source := range list {
		byUser[source.Username] = source.Folder
	}
	if byUser["deploy"] != "/srv/keys/.ssh" || byUser["root"] != "/root/.ssh" {
		t.Fatalf("sources = %+v", byUser)
	}
}

func TestKeySourceValidation(t *testing.T) {
	svc, _, _ := newService(t)
	ctx := context.Background()
	if _, err := svc.SaveSource(ctx, "srv-1", "deploy", "relative/path"); err == nil {
		t.Fatal("expected relative folder rejection")
	}
	if _, err := svc.SaveSource(ctx, "srv-1", "deploy", "/home/deploy/../root/.ssh"); err == nil {
		t.Fatal("expected traversal rejection")
	}
	if _, err := svc.SaveSource(ctx, "srv-1", "bad user", "/home/deploy/.ssh"); err == nil {
		t.Fatal("expected invalid user rejection")
	}
	if _, err := svc.SaveSource(ctx, "", "deploy", "/home/deploy/.ssh"); err == nil {
		t.Fatal("expected missing server rejection")
	}
}
