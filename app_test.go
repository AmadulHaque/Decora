package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"daystack/internal/store"
)

func TestBackupNowAndList(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	app := newApp(st)

	first, err := app.BackupNow()
	if err != nil {
		t.Fatalf("backup: %v", err)
	}
	if _, err := os.Stat(first.Path); err != nil {
		t.Fatalf("backup file: %v", err)
	}
	if first.Size <= 0 {
		t.Errorf("backup size = %d, want > 0", first.Size)
	}

	if _, err := app.BackupNow(); err != nil {
		t.Fatalf("second backup: %v", err)
	}
	list, err := app.ListBackups()
	if err != nil {
		t.Fatalf("list backups: %v", err)
	}
	if len(list) != 2 {
		t.Errorf("backups = %d, want 2", len(list))
	}
	if app.DataFolder() != filepath.Dir(st.Path) {
		t.Errorf("data folder = %q", app.DataFolder())
	}
}

func TestConfirmQuitHonorsSettingAndTabs(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	app := newApp(st)
	ctx := context.Background()

	// Default is to ask, but only when closable tabs are open.
	if app.confirmQuitOnClose() {
		t.Error("asked with no open tabs")
	}
	app.SetOpenTabCount(2)
	if !app.confirmQuitOnClose() {
		t.Error("did not ask with open tabs and default setting")
	}
	if err := app.SetSetting("confirm_quit", "false"); err != nil {
		t.Fatal(err)
	}
	if app.confirmQuitOnClose() {
		t.Error("asked while confirm_quit=false")
	}
	_ = ctx
}
