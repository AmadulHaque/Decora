package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"decora/internal/store"
)

func seedDatabase(t *testing.T, path, probe string) {
	t.Helper()
	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("open seed database %s: %v", path, err)
	}
	if _, err := st.DB.Exec(`INSERT INTO settings (key, value) VALUES ('probe', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, probe); err != nil {
		st.Close()
		t.Fatalf("seed probe in %s: %v", path, err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close seed database %s: %v", path, err)
	}
}

func readProbe(t *testing.T, path string) string {
	t.Helper()
	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("open migrated database %s: %v", path, err)
	}
	defer st.Close()
	var probe string
	if err := st.DB.QueryRow(`SELECT value FROM settings WHERE key = 'probe'`).Scan(&probe); err != nil {
		t.Fatalf("read probe from %s: %v", path, err)
	}
	return probe
}

func assertFileExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected file %s: %v", path, err)
	}
}

func assertFileAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be absent, stat err = %v", path, err)
	}
}

func TestResolveDataDirFreshInstall(t *testing.T) {
	base := t.TempDir()
	dir, err := resolveDataDir(base)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(base, "Decora", "data")
	if dir != want {
		t.Fatalf("data dir = %q, want %q", dir, want)
	}
	assertFileAbsent(t, filepath.Join(base, "Daystack"))
	assertFileAbsent(t, filepath.Join(base, "AmarHisab"))
	assertFileAbsent(t, dir)
}

func TestResolveDataDirMigratesLegacyData(t *testing.T) {
	for _, tc := range []struct {
		name   string
		legacy string
	}{
		{name: "daystack", legacy: "Daystack"},
		{name: "amarhisab", legacy: "AmarHisab"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			legacyDir := filepath.Join(base, tc.legacy, "data")
			backupDir := filepath.Join(legacyDir, "backups")
			if err := os.MkdirAll(backupDir, 0o755); err != nil {
				t.Fatal(err)
			}
			seedDatabase(t, filepath.Join(legacyDir, "hisab.db"), "legacy-"+tc.name)
			if err := os.WriteFile(filepath.Join(backupDir, "Daystack-1.db"), []byte("backup"), 0o644); err != nil {
				t.Fatal(err)
			}

			dir, err := resolveDataDir(base)
			if err != nil {
				t.Fatal(err)
			}
			if want := filepath.Join(base, "Decora", "data"); dir != want {
				t.Fatalf("data dir = %q, want %q", dir, want)
			}
			if got := readProbe(t, filepath.Join(dir, "hisab.db")); got != "legacy-"+tc.name {
				t.Fatalf("migrated probe = %q", got)
			}
			assertFileExists(t, filepath.Join(dir, "backups", "Daystack-1.db"))
			assertFileExists(t, filepath.Join(legacyDir, "hisab.db"))
			assertFileExists(t, filepath.Join(legacyDir, "backups", "Daystack-1.db"))
			assertFileAbsent(t, dir+".migrating")

			// A second launch must prefer the Decora copy and never overwrite it.
			seedDatabase(t, filepath.Join(dir, "hisab.db"), "new-decora")
			seedDatabase(t, filepath.Join(legacyDir, "hisab.db"), "changed-legacy")
			if _, err := resolveDataDir(base); err != nil {
				t.Fatal(err)
			}
			if got := readProbe(t, filepath.Join(dir, "hisab.db")); got != "new-decora" {
				t.Fatalf("new Decora db was overwritten: %q", got)
			}
			if got := readProbe(t, filepath.Join(legacyDir, "hisab.db")); got != "changed-legacy" {
				t.Fatalf("legacy db was modified: %q", got)
			}
		})
	}
}

func TestResolveDataDirBothLegacyAndExisting(t *testing.T) {
	t.Run("prefers existing Decora data", func(t *testing.T) {
		base := t.TempDir()
		daystack := filepath.Join(base, "Daystack", "data")
		amar := filepath.Join(base, "AmarHisab", "data")
		decora := filepath.Join(base, "Decora", "data")
		seedDatabase(t, filepath.Join(daystack, "hisab.db"), "daystack")
		seedDatabase(t, filepath.Join(amar, "hisab.db"), "amarhisab")
		seedDatabase(t, filepath.Join(decora, "hisab.db"), "decora-current")

		dir, err := resolveDataDir(base)
		if err != nil {
			t.Fatal(err)
		}
		if got := readProbe(t, filepath.Join(dir, "hisab.db")); got != "decora-current" {
			t.Fatalf("Decora data was not preferred: %q", got)
		}
		if got := readProbe(t, filepath.Join(daystack, "hisab.db")); got != "daystack" {
			t.Fatalf("Daystack legacy was modified: %q", got)
		}
		if got := readProbe(t, filepath.Join(amar, "hisab.db")); got != "amarhisab" {
			t.Fatalf("AmarHisab legacy was modified: %q", got)
		}
	})

	t.Run("prefers Daystack over AmarHisab when both legacy exist", func(t *testing.T) {
		base := t.TempDir()
		daystack := filepath.Join(base, "Daystack", "data")
		amar := filepath.Join(base, "AmarHisab", "data")
		seedDatabase(t, filepath.Join(daystack, "hisab.db"), "daystack")
		seedDatabase(t, filepath.Join(amar, "hisab.db"), "amarhisab")

		dir, err := resolveDataDir(base)
		if err != nil {
			t.Fatal(err)
		}
		if got := readProbe(t, filepath.Join(dir, "hisab.db")); got != "daystack" {
			t.Fatalf("expected Daystack data, got %q", got)
		}
		if got := readProbe(t, filepath.Join(amar, "hisab.db")); got != "amarhisab" {
			t.Fatalf("AmarHisab legacy was modified: %q", got)
		}
	})
}

func TestResolveDataDirPartialCopyIsRedone(t *testing.T) {
	t.Run("final dir without database", func(t *testing.T) {
		base := t.TempDir()
		legacy := filepath.Join(base, "Daystack", "data")
		seedDatabase(t, filepath.Join(legacy, "hisab.db"), "legacy")
		decora := filepath.Join(base, "Decora", "data")
		if err := os.MkdirAll(filepath.Join(decora, "backups"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(decora, "backups", "partial.db"), []byte("partial"), 0o644); err != nil {
			t.Fatal(err)
		}
		// Simulate a crash mid-copy leaving a stale staging directory.
		if err := os.MkdirAll(decora+".migrating", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(decora+".migrating", "junk"), []byte("stale"), 0o644); err != nil {
			t.Fatal(err)
		}

		dir, err := resolveDataDir(base)
		if err != nil {
			t.Fatal(err)
		}
		if got := readProbe(t, filepath.Join(dir, "hisab.db")); got != "legacy" {
			t.Fatalf("probe = %q, want legacy", got)
		}
		assertFileAbsent(t, decora+".migrating")
		assertFileAbsent(t, filepath.Join(decora, "backups", "partial.db"))
		assertFileExists(t, filepath.Join(legacy, "hisab.db"))
	})

	t.Run("truncated partial database is not trusted", func(t *testing.T) {
		base := t.TempDir()
		legacy := filepath.Join(base, "AmarHisab", "data")
		seedDatabase(t, filepath.Join(legacy, "hisab.db"), "legacy")
		decora := filepath.Join(base, "Decora", "data")
		if err := os.MkdirAll(decora, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(decora, "hisab.db"), []byte("not-a-sqlite-db"), 0o644); err != nil {
			t.Fatal(err)
		}

		dir, err := resolveDataDir(base)
		if err != nil {
			t.Fatal(err)
		}
		if got := readProbe(t, filepath.Join(dir, "hisab.db")); got != "legacy" {
			t.Fatalf("probe = %q, want legacy", got)
		}
		assertFileExists(t, filepath.Join(legacy, "hisab.db"))
	})
}

func TestResolveDataDirRejectsInvalidLegacyCopy(t *testing.T) {
	base := t.TempDir()
	legacy := filepath.Join(base, "Daystack", "data")
	if err := os.MkdirAll(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "hisab.db"), []byte("corrupt"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveDataDir(base); err == nil {
		t.Fatal("expected invalid legacy database to fail migration")
	}
	body, err := os.ReadFile(filepath.Join(legacy, "hisab.db"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "corrupt" {
		t.Fatalf("legacy file was modified: %q", body)
	}
	assertFileAbsent(t, filepath.Join(base, "Decora", "data", "hisab.db"))
	assertFileAbsent(t, filepath.Join(base, "Decora", "data.migrating"))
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

func TestSettingsMigrationRenamesLegacyDefaultsOnly(t *testing.T) {
	for _, value := range []string{"Daystack", "daystack", "AmarHisab", "amarhisab", "Amar Hisab"} {
		t.Run("legacy-"+value, func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			app := newApp(st)
			ctx := context.Background()
			if err := app.SetSetting("brand_name", value); err != nil {
				t.Fatal(err)
			}
			if err := app.SetSetting("google_sheet_name", "Daystack Finance"); err != nil {
				t.Fatal(err)
			}
			if err := app.SetSetting("services_initialized", "true"); err != nil {
				t.Fatal(err)
			}
			if err := app.ensureDefaults(ctx); err != nil {
				t.Fatal(err)
			}
			settings, err := app.GetSettings()
			if err != nil {
				t.Fatal(err)
			}
			if settings["brand_name"] != "Decora" {
				t.Errorf("legacy default brand %q became %q", value, settings["brand_name"])
			}
			if settings["google_sheet_name"] != "Daystack Finance" {
				t.Errorf("existing spreadsheet name was changed: %q", settings["google_sheet_name"])
			}
		})
	}

	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app := newApp(st)
	if err := app.SetSetting("brand_name", "Muse Studio"); err != nil {
		t.Fatal(err)
	}
	if err := app.SetSetting("services_initialized", "true"); err != nil {
		t.Fatal(err)
	}
	if err := app.ensureDefaults(context.Background()); err != nil {
		t.Fatal(err)
	}
	settings, err := app.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if settings["brand_name"] != "Muse Studio" {
		t.Errorf("custom brand was changed: %q", settings["brand_name"])
	}
}

func TestFreshSettingsUseDecoraAndFinance(t *testing.T) {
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
	if settings["brand_name"] != "Decora" {
		t.Errorf("fresh brand = %q", settings["brand_name"])
	}
	if settings["google_sheet_name"] != "Decora Finance" {
		t.Errorf("fresh sheet name = %q", settings["google_sheet_name"])
	}
	if settings["enabled_services"] != `["finance","servers","databases","notes"]` {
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
	if !strings.HasPrefix(first.Name, "Decora-") {
		t.Errorf("backup name = %q, want Decora- prefix", first.Name)
	}
	if _, err := os.Stat(first.Path); err != nil {
		t.Fatalf("backup file: %v", err)
	}
	if first.Size <= 0 {
		t.Errorf("backup size = %d, want > 0", first.Size)
	}

	// Old Daystack-era backups must still be listed for restore.
	legacyBackup := filepath.Join(app.backupsDir(), "Daystack-2026-12-01-000000-000.db")
	if err := os.WriteFile(legacyBackup, []byte("legacy-backup"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := app.BackupNow(); err != nil {
		t.Fatalf("second backup: %v", err)
	}
	list, err := app.ListBackups()
	if err != nil {
		t.Fatalf("list backups: %v", err)
	}
	if len(list) != 3 {
		t.Errorf("backups = %d, want 3 (including legacy Daystack backup)", len(list))
	}
	foundLegacy := false
	for _, item := range list {
		if item.Name == "Daystack-2026-12-01-000000-000.db" {
			foundLegacy = true
		}
	}
	if !foundLegacy {
		t.Errorf("legacy backup missing from list: %+v", list)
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

func TestPublicEditionExcludesFinance(t *testing.T) {
	previous := edition
	edition = "public"
	defer func() { edition = previous }()

	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app := newApp(st)
	ctx := context.Background()
	if err := app.ensureDefaults(ctx); err != nil {
		t.Fatal(err)
	}
	settings, err := app.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if settings["brand_name"] != "Decora" {
		t.Errorf("public brand = %q", settings["brand_name"])
	}
	if settings["enabled_services"] != `["servers","databases","notes"]` {
		t.Errorf("public enabled services = %q", settings["enabled_services"])
	}
	if accounts, err := app.GetAccounts(false); err != nil || len(accounts) != 0 {
		t.Errorf("expected Finance API to be silent/no-op in public build, got accounts=%v err=%v", accounts, err)
	}
	if data, err := app.GetDashboard(); err != nil || data.TotalBalance != 0 {
		t.Errorf("expected empty dashboard without error in public build, got %+v err=%v", data, err)
	}
	if _, err := app.GetServers(); err != nil {
		t.Errorf("servers API should work in public build: %v", err)
	}

	// Existing personal-edition settings lose Finance without losing other services.
	st2, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	app2 := newApp(st2)
	if err := app2.SetSetting("enabled_services", `["finance","servers"]`); err != nil {
		t.Fatal(err)
	}
	if err := app2.SetSetting("services_initialized", "true"); err != nil {
		t.Fatal(err)
	}
	if err := app2.ensureDefaults(ctx); err != nil {
		t.Fatal(err)
	}
	settings, err = app2.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if settings["enabled_services"] != `["servers"]` {
		t.Errorf("normalized public services = %q, want [\"servers\"]", settings["enabled_services"])
	}
}

func TestPersonalEditionKeepsFinance(t *testing.T) {
	if !financeEnabled() || !validService("finance") {
		t.Fatal("personal edition must include Finance")
	}
}
