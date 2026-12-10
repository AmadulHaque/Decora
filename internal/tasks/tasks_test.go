package tasks_test

import (
	"context"
	"path/filepath"
	"testing"

	"daystack/internal/store"
	"daystack/internal/tasks"
)

func TestTaskLifecycle(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	svc := tasks.New(st.DB)

	created, err := svc.Create(ctx, "  Pay electricity bill  ")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Title != "Pay electricity bill" {
		t.Errorf("title = %q", created.Title)
	}

	if err := svc.SetDone(ctx, created.ID, true); err != nil {
		t.Fatal(err)
	}
	list, err := svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || !list[0].Done {
		t.Errorf("list = %+v", list)
	}

	if err := svc.Delete(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	list, _ = svc.List(ctx)
	if len(list) != 0 {
		t.Errorf("tasks after delete = %d, want 0", len(list))
	}

	if _, err := svc.Create(ctx, "   "); err == nil {
		t.Error("expected blank title to fail")
	}
}
