package main

import (
	"context"
	"embed"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"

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
		Title:            "daystack",
		Width:            1280,
		Height:           800,
		MinWidth:         960,
		MinHeight:        640,
		BackgroundColour: &options.RGBA{R: 255, G: 255, B: 255, A: 1},
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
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
	return filepath.Join(base, "AmarHisab", "data"), nil
}
