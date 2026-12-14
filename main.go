package main

import (
	"context"
	"embed"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"

	"daystack/internal/store"
)

//go:embed all:frontend/dist
var assets embed.FS

var version = "dev"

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
		Title:            "Daystack",
		Width:            1280,
		Height:           800,
		MinWidth:         960,
		MinHeight:        640,
		BackgroundColour: &options.RGBA{R: 244, G: 242, B: 237, A: 1},
		AssetServer:      &assetserver.Options{Assets: assets},
		Mac: &mac.Options{
			// Keep the native traffic lights but let the webview own the title
			// bar area, so the tab strip is the top chrome. Edge/corner resizing
			// and the green-button zoom/fullscreen behaviour are unchanged.
			TitleBar:             mac.TitleBarHiddenInset(),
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
	if custom := os.Getenv("DAYSTACK_DATA_DIR"); custom != "" {
		return custom, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return resolveDataDir(base)
}

// resolveDataDir prefers Daystack, but safely copies a legacy AmarHisab data
// directory on first launch. The legacy folder is never modified or deleted.
func resolveDataDir(base string) (string, error) {
	dir := filepath.Join(base, "Daystack", "data")
	legacy := filepath.Join(base, "AmarHisab", "data")
	if err := migrateLegacyData(dir, legacy); err != nil {
		return "", err
	}
	return dir, nil
}

func migrateLegacyData(dir, legacy string) error {
	if _, err := os.Stat(filepath.Join(dir, "hisab.db")); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	if _, err := os.Stat(filepath.Join(legacy, "hisab.db")); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create Daystack data dir: %w", err)
	}
	if err := copyTree(legacy, dir); err != nil {
		return fmt.Errorf("copy legacy AmarHisab data: %w", err)
	}
	println("data: copied legacy AmarHisab data to", dir)
	return nil
}

// copyTree copies files and folders without overwriting existing destination
// files, so a partially migrated Daystack folder is never damaged.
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
		if _, err := os.Stat(target); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return err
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
		closeErr := out.Close()
		in.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
