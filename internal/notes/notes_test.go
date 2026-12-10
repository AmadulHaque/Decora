package notes_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"daystack/internal/notes"
	"daystack/internal/store"
)

func newService(t *testing.T) (*notes.Service, func()) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return notes.New(st.DB), func() { _ = st.Close() }
}

func TestNoteLifecycleAndPreview(t *testing.T) {
	svc, closeStore := newService(t)
	defer closeStore()
	ctx := context.Background()

	created, err := svc.Create(ctx, "", "# Runbook\n\n**Restart** nginx `today`.", "notes")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Title != "Untitled" {
		t.Errorf("title = %q, want Untitled", created.Title)
	}

	list, err := svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("notes = %d, want 1", len(list))
	}
	if strings.ContainsAny(list[0].Preview, "#*`") {
		t.Errorf("preview not stripped: %q", list[0].Preview)
	}
	if !strings.Contains(list[0].Preview, "Restart nginx today.") {
		t.Errorf("preview = %q", list[0].Preview)
	}

	if _, err := svc.Update(ctx, created.ID, "Runbook", "updated body", ""); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, err := svc.Get(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Runbook" || got.Content != "updated body" {
		t.Errorf("note = %+v", got)
	}

	if err := svc.Delete(ctx, created.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := svc.Get(ctx, created.ID); err == nil {
		t.Error("expected deleted note to be unavailable")
	}
	list, _ = svc.List(ctx)
	if len(list) != 0 {
		t.Errorf("notes after delete = %d, want 0", len(list))
	}
}
