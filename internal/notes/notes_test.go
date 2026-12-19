package notes_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"decora/internal/apperr"
	"decora/internal/notes"
	"decora/internal/store"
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

func noteErrorCode(err error) string {
	var target *apperr.Error
	if errors.As(err, &target) {
		return target.Code
	}
	return ""
}

func TestFoldersTreeCountsAndPages(t *testing.T) {
	svc, closeStore := newService(t)
	defer closeStore()
	ctx := context.Background()

	work, err := svc.CreateFolder(ctx, "Work", "")
	if err != nil {
		t.Fatalf("create work: %v", err)
	}
	projects, err := svc.CreateFolder(ctx, "Projects", work.ID)
	if err != nil {
		t.Fatalf("create projects: %v", err)
	}
	page, err := svc.CreateIn(ctx, projects.ID, "Roadmap", "body", "notes")
	if err != nil {
		t.Fatalf("create page: %v", err)
	}
	if page.FolderID != projects.ID {
		t.Errorf("page folder = %q, want %q", page.FolderID, projects.ID)
	}
	root, err := svc.Create(ctx, "Root page", "", "notes")
	if err != nil {
		t.Fatal(err)
	}
	if root.FolderID != "" {
		t.Errorf("root page folder = %q, want empty", root.FolderID)
	}

	folders, err := svc.ListFolders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]notes.Folder{}
	for _, folder := range folders {
		byID[folder.ID] = folder
	}
	if byID[work.ID].FolderCount != 1 {
		t.Errorf("work subfolders = %d, want 1", byID[work.ID].FolderCount)
	}
	if byID[projects.ID].PageCount != 1 {
		t.Errorf("projects pages = %d, want 1", byID[projects.ID].PageCount)
	}
	list, err := svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, meta := range list {
		if meta.ID == page.ID {
			found = true
			if meta.FolderID != projects.ID {
				t.Errorf("list folder = %q", meta.FolderID)
			}
		}
	}
	if !found {
		t.Error("page missing from list")
	}
}

func TestFolderRenameMoveAndCyclePrevention(t *testing.T) {
	svc, closeStore := newService(t)
	defer closeStore()
	ctx := context.Background()

	work, _ := svc.CreateFolder(ctx, "Work", "")
	projects, _ := svc.CreateFolder(ctx, "Projects", work.ID)
	if _, err := svc.RenameFolder(ctx, projects.ID, "Active projects"); err != nil {
		t.Fatalf("rename: %v", err)
	}

	if err := svc.MoveFolder(ctx, work.ID, projects.ID); noteErrorCode(err) != "note_folder_cycle" {
		t.Fatalf("move into descendant code = %q, err = %v", noteErrorCode(err), err)
	}
	if err := svc.MoveFolder(ctx, work.ID, work.ID); noteErrorCode(err) != "note_folder_cycle" {
		t.Fatalf("move into self code = %q, err = %v", noteErrorCode(err), err)
	}
	if err := svc.MoveFolder(ctx, projects.ID, ""); err != nil {
		t.Fatalf("move to root: %v", err)
	}
	folder, err := svc.GetFolder(ctx, projects.ID)
	if err != nil {
		t.Fatal(err)
	}
	if folder.ParentID != "" || folder.Name != "Active projects" {
		t.Errorf("folder = %+v", folder)
	}
}

func TestDeleteFolderMovesContentsUp(t *testing.T) {
	svc, closeStore := newService(t)
	defer closeStore()
	ctx := context.Background()

	work, _ := svc.CreateFolder(ctx, "Work", "")
	projects, _ := svc.CreateFolder(ctx, "Projects", work.ID)
	page, _ := svc.CreateIn(ctx, work.ID, "Notes page", "body", "notes")

	if err := svc.DeleteFolder(ctx, work.ID, "move"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := svc.GetFolder(ctx, work.ID); noteErrorCode(err) != "note_folder_not_found" {
		t.Fatalf("deleted folder still found: %v", err)
	}
	moved, err := svc.GetFolder(ctx, projects.ID)
	if err != nil {
		t.Fatal(err)
	}
	if moved.ParentID != "" {
		t.Errorf("subfolder parent = %q, want root", moved.ParentID)
	}
	note, err := svc.Get(ctx, page.ID)
	if err != nil {
		t.Fatal(err)
	}
	if note.FolderID != "" {
		t.Errorf("page folder = %q, want root", note.FolderID)
	}
}

func TestDeleteFolderWithContents(t *testing.T) {
	svc, closeStore := newService(t)
	defer closeStore()
	ctx := context.Background()

	work, _ := svc.CreateFolder(ctx, "Work", "")
	projects, _ := svc.CreateFolder(ctx, "Projects", work.ID)
	page, _ := svc.CreateIn(ctx, projects.ID, "Deep page", "body", "notes")

	if err := svc.DeleteFolder(ctx, work.ID, "delete"); err != nil {
		t.Fatalf("delete all: %v", err)
	}
	folders, _ := svc.ListFolders(ctx)
	if len(folders) != 0 {
		t.Errorf("folders remain: %+v", folders)
	}
	if _, err := svc.Get(ctx, page.ID); noteErrorCode(err) != "note_not_found" {
		t.Fatalf("deleted page still readable: %v", err)
	}
	list, _ := svc.List(ctx)
	for _, meta := range list {
		if meta.ID == page.ID {
			t.Error("deleted page still listed")
		}
	}
}

func TestSearchFindsBodyWithFolderPath(t *testing.T) {
	svc, closeStore := newService(t)
	defer closeStore()
	ctx := context.Background()

	work, _ := svc.CreateFolder(ctx, "Work", "")
	projects, _ := svc.CreateFolder(ctx, "Projects", work.ID)
	page, _ := svc.CreateIn(ctx, projects.ID, "Roadmap", "Find the needle in the body", "notes")
	other, _ := svc.CreateIn(ctx, "", "Other", "nothing here", "notes")

	results, err := svc.Search(ctx, "needle")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].ID != page.ID {
		t.Fatalf("results = %+v", results)
	}
	if results[0].FolderPath != "Notes / Work / Projects" {
		t.Errorf("path = %q", results[0].FolderPath)
	}
	all, _ := svc.Search(ctx, "nothing")
	if len(all) != 1 || all[0].ID != other.ID || all[0].FolderPath != "Notes" {
		t.Errorf("root search = %+v", all)
	}
}

func TestCreateInMissingFolderIsRejected(t *testing.T) {
	svc, closeStore := newService(t)
	defer closeStore()
	ctx := context.Background()
	if _, err := svc.CreateIn(ctx, "missing", "Page", "", "notes"); noteErrorCode(err) != "note_folder_not_found" {
		t.Fatalf("code = %q, err = %v", noteErrorCode(err), err)
	}
}

func TestNoteEditFolderAndSavePersistAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	svc := notes.New(st.DB)
	work, err := svc.CreateFolder(ctx, "Clients", "")
	if err != nil {
		t.Fatal(err)
	}
	client, err := svc.CreateFolder(ctx, "Acme", work.ID)
	if err != nil {
		t.Fatal(err)
	}
	page, err := svc.CreateIn(ctx, client.ID, "Kickoff", "first draft", "notes")
	if err != nil {
		t.Fatal(err)
	}
	updated, err := svc.Update(ctx, page.ID, "Acme kickoff", "# Agenda\n- intro\n- **budget**", "")
	if err != nil {
		t.Fatalf("update note: %v", err)
	}
	if updated.Title != "Acme kickoff" || !strings.Contains(updated.Content, "**budget**") {
		t.Fatalf("updated note = %+v", updated)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	st2, err := store.Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer st2.Close()
	svc2 := notes.New(st2.DB)
	reopened, err := svc2.Get(ctx, page.ID)
	if err != nil {
		t.Fatalf("get reopened note: %v", err)
	}
	if reopened.Title != "Acme kickoff" || reopened.Content != "# Agenda\n- intro\n- **budget**" || reopened.FolderID != client.ID {
		t.Fatalf("reopened note lost data: %+v", reopened)
	}
	folders, err := svc2.ListFolders(ctx)
	if err != nil || len(folders) != 2 {
		t.Fatalf("reopened folders = %+v err=%v", folders, err)
	}
	byID := map[string]notes.Folder{}
	for _, f := range folders {
		byID[f.ID] = f
	}
	if byID[client.ID].ParentID != work.ID || byID[client.ID].PageCount != 1 {
		t.Errorf("reopened nested folder wrong: %+v", byID[client.ID])
	}
	list, _ := svc2.List(ctx)
	if len(list) != 1 || list[0].Title != "Acme kickoff" || !strings.Contains(list[0].Preview, "Agenda") {
		t.Errorf("reopened list = %+v", list)
	}
}
