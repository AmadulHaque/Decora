package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"daystack/internal/store"
)

func TestResolveDataDirMigratesLegacyData(t *testing.T) {
	base := t.TempDir()
	legacy := filepath.Join(base, "AmarHisab", "data")
	if err := os.MkdirAll(filepath.Join(legacy, "backups"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "hisab.db"), []byte("legacy-db"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "backups", "Daystack-1.db"), []byte("backup"), 0o644); err != nil {
		t.Fatal(err)
	}

	dir, err := resolveDataDir(base)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(base, "Daystack", "data"); dir != want {
		t.Errorf("data dir = %q, want %q", dir, want)
	}
	body, err := os.ReadFile(filepath.Join(dir, "hisab.db"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "legacy-db" {
		t.Errorf("migrated db = %q", body)
	}
	if _, err := os.Stat(filepath.Join(dir, "backups", "Daystack-1.db")); err != nil {
		t.Errorf("backups were not migrated: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, "hisab.db")); err != nil {
		t.Errorf("legacy data was removed: %v", err)
	}

	// A second launch must prefer the Daystack copy and never overwrite it.
	if err := os.WriteFile(filepath.Join(dir, "hisab.db"), []byte("new-db"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "hisab.db"), []byte("changed-legacy"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveDataDir(base); err != nil {
		t.Fatal(err)
	}
	body, err = os.ReadFile(filepath.Join(dir, "hisab.db"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "new-db" {
		t.Errorf("new db was overwritten: %q", body)
	}
}

func TestLogClientErrorWritesFile(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app := newApp(st)
	if err := app.LogClientError("render crash", "Error: boom\n  at Page"); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(dir, "client-errors.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "render crash") ||
		!strings.Contains(string(body), "Error: boom") {
		t.Errorf("client error log = %q", body)
	}
}

func TestSettingsMigrationPreservesCustomBrandAndUsedServices(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app := newApp(st)
	ctx := context.Background()

	if err := app.SetSetting("brand_name", "Test"); err != nil {
		t.Fatal(err)
	}
	if err := app.SetSetting("enabled_services", `["finance"]`); err != nil {
		t.Fatal(err)
	}
	now := "2026-12-11T00:00:00Z"
	if _, err := st.DB.Exec(`INSERT INTO servers
		(id, name, host, port, username, auth_type, sort_order, created_at, updated_at)
		VALUES ('s1', 'Prod', 'host', 22, 'root', 'password', 0, ?, ?)`, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO notes
		(id, title, content, sort_order, created_at, updated_at)
		VALUES ('n1', 'Runbook', 'text', 0, ?, ?)`, now, now); err != nil {
		t.Fatal(err)
	}

	if err := app.ensureDefaults(ctx); err != nil {
		t.Fatal(err)
	}
	settings, err := app.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if settings["brand_name"] != "Test" {
		t.Errorf("custom brand was reset: %q", settings["brand_name"])
	}
	want := `["finance","servers","notes"]`
	if settings["enabled_services"] != want {
		t.Errorf("enabled services = %q, want %q", settings["enabled_services"], want)
	}
	if settings["services_initialized"] != "true" {
		t.Errorf("services_initialized = %q", settings["services_initialized"])
	}
}

func TestFreshSettingsUseDaystackAndFinance(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app := newApp(st)
	if err := app.ensureDefaults(context.Background()); err != nil {
		t.Fatal(err)
	}
	settings, err := app.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if settings["brand_name"] != "Daystack" {
		t.Errorf("fresh brand = %q", settings["brand_name"])
	}
	if settings["enabled_services"] != `["finance"]` {
		t.Errorf("fresh services = %q", settings["enabled_services"])
	}
}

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
