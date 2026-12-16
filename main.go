package main

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"

	"decora/internal/store"
)

//go:embed all:frontend/dist
var assets embed.FS

var version = "dev"
var edition = "personal"

func main() {
	dir, err := dataDir()
	if err != nil {
		log.Fatal(err)
	}
	st, err := store.Open(filepath.Join(dir, "hisab.db"))
	if err != nil {
		log.Fatal(err)
	}

	app := newApp(st)

	err = wails.Run(&options.App{
		Title:            "Decora",
		Width:            1280,
		Height:           800,
		MinWidth:         960,
		MinHeight:        640,
		BackgroundColour: &options.RGBA{R: 244, G: 242, B: 237, A: 1},
		AssetServer:      &assetserver.Options{Assets: assets},
		Mac: &mac.Options{
			// Keep the native traffic lights but let the webview own the title
			// bar area, so the tab strip is the top chrome. Hidden (without the
			// extra NSToolbar) keeps the buttons in a compact 28px titlebar.
			TitleBar:             mac.TitleBarHidden(),
			WindowIsTranslucent:  false,
			WebviewIsTransparent: false,
			Preferences: &mac.Preferences{
				FullscreenEnabled: mac.Enabled,
			},
		},
		OnStartup:  app.startup,
		OnShutdown: app.shutdown,
		OnBeforeClose: func(context.Context) bool {
			if app.confirmQuitOnClose() {
				app.emitQuitPrompt()
				return true
			}
			return false
		},
		Bind: []interface{}{app},
	})
	if err != nil {
		log.Fatal(err)
	}
}

func dataDir() (string, error) {
	if custom := os.Getenv("DECORA_DATA_DIR"); custom != "" {
		return custom, nil
	}
	if custom := os.Getenv("DAYSTACK_DATA_DIR"); custom != "" {
		return custom, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return resolveDataDir(base)
}

// resolveDataDir prefers an existing Decora data directory. If there is none,
// it copies legacy Daystack/AmarHisab data into a staging folder, verifies the
// copied SQLite database opens with matching table row counts, and only then
// renames the staging folder into place. Legacy folders are never modified or
// deleted, and partial/stale copies are redone on the next launch.
func resolveDataDir(base string) (string, error) {
	dir := filepath.Join(base, "Decora", "data")
	staging := dir + ".migrating"
	dbPath := filepath.Join(dir, "hisab.db")

	if fileExists(dbPath) && verifySQLite(dbPath) == nil {
		_ = os.RemoveAll(staging)
		return dir, nil
	}

	for _, legacy := range []string{
		filepath.Join(base, "Daystack", "data"),
		filepath.Join(base, "AmarHisab", "data"),
	} {
		if !fileExists(filepath.Join(legacy, "hisab.db")) {
			continue
		}
		if err := migrateLegacyData(dir, legacy); err != nil {
			return "", err
		}
		return dir, nil
	}

	if fileExists(dbPath) {
		if err := verifySQLite(dbPath); err != nil {
			return "", fmt.Errorf("Decora data database is unreadable: %w", err)
		}
	}
	_ = os.RemoveAll(staging)
	return dir, nil
}

func migrateLegacyData(dir, legacy string) error {
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("create Decora data folder: %w", err)
	}
	staging := dir + ".migrating"
	if err := os.RemoveAll(staging); err != nil {
		return fmt.Errorf("clear partial Decora migration: %w", err)
	}
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return fmt.Errorf("create Decora data dir: %w", err)
	}
	if err := copyTree(legacy, staging); err != nil {
		return fmt.Errorf("copy legacy data: %w", err)
	}
	if err := verifyCopy(filepath.Join(legacy, "hisab.db"), filepath.Join(staging, "hisab.db")); err != nil {
		_ = os.RemoveAll(staging)
		return fmt.Errorf("verify legacy data copy: %w", err)
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("replace partial Decora data: %w", err)
	}
	if err := os.Rename(staging, dir); err != nil {
		return fmt.Errorf("activate migrated Decora data: %w", err)
	}
	println("data: copied legacy data to", dir)
	return nil
}

// copyTree copies files and folders into an empty staging destination. Files
// are fsynced before close; the source tree is only read.
func copyTree(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		source := filepath.Join(src, entry.Name())
		target := filepath.Join(dst, entry.Name())
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if err := os.MkdirAll(target, info.Mode().Perm()); err != nil {
				return err
			}
			if err := copyTree(source, target); err != nil {
				return err
			}
			continue
		}
		in, err := os.Open(source)
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
		if err != nil {
			in.Close()
			return err
		}
		_, copyErr := io.Copy(out, in)
		syncErr := out.Sync()
		closeErr := out.Close()
		in.Close()
		if copyErr != nil {
			return copyErr
		}
		if syncErr != nil {
			return syncErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func openSQLite(path string, readOnly bool) (*sql.DB, error) {
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)"
	if readOnly {
		dsn += "&mode=ro"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func verifySQLite(path string) error {
	db, err := openSQLite(path, false)
	if err != nil {
		return err
	}
	defer db.Close()
	return quickCheck(db)
}

func quickCheck(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA quick_check`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var result string
	if rows.Next() {
		if err := rows.Scan(&result); err != nil {
			return err
		}
		if result != "ok" {
			return fmt.Errorf("SQLite integrity check failed: %s", result)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if result == "" {
		return fmt.Errorf("SQLite integrity check returned no result")
	}
	return nil
}

func verifyCopy(sourcePath, copyPath string) error {
	source, err := readRowCounts(sourcePath, true)
	if err != nil {
		return fmt.Errorf("open legacy database: %w", err)
	}
	copied, err := readRowCounts(copyPath, false)
	if err != nil {
		return fmt.Errorf("open copied database: %w", err)
	}
	if len(source) != len(copied) {
		return fmt.Errorf("table count mismatch: source %d, copy %d", len(source), len(copied))
	}
	for table, want := range source {
		got, ok := copied[table]
		if !ok {
			return fmt.Errorf("table %q is missing from the copy", table)
		}
		if got != want {
			return fmt.Errorf("row count mismatch for %q: source %d, copy %d", table, want, got)
		}
	}
	return nil
}

func readRowCounts(path string, readOnly bool) (map[string]int64, error) {
	db, err := openSQLite(path, readOnly)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if err := quickCheck(db); err != nil {
		return nil, err
	}
	rows, err := db.Query(`SELECT name FROM sqlite_master
		WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return nil, err
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	counts := make(map[string]int64, len(tables))
	for _, table := range tables {
		quoted := `"` + strings.ReplaceAll(table, `"`, `""`) + `"`
		var count int64
		if err := db.QueryRow(`SELECT COUNT(*) FROM ` + quoted).Scan(&count); err != nil {
			return nil, fmt.Errorf("count %q: %w", table, err)
		}
		counts[table] = count
	}
	return counts, nil
}
