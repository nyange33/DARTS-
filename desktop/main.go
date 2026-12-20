package main

import (
	"embed"
	"errors"
	"io/fs"
	"log"
	"net/http"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"

	"github.com/nyange33/darts/internal/run"
	"github.com/nyange33/darts/internal/siteassets"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	backend, err := run.Open()
	if err != nil {
		reportStartError(err)
		return
	}
	defer backend.Store.Close()

	site, err := fs.Sub(siteassets.FS, "dist")
	if err != nil {
		log.Fatal(err)
	}
	ln, err := backend.Bind()
	if err != nil {
		reportError(run.ListenErrorText(backend.Addr, err))
		return
	}
	go func() {
		if err := backend.Serve(ln, site); err != nil && !errors.Is(err, http.ErrServerClosed) {
			reportError(run.ListenErrorText(backend.Addr, err))
		}
	}()

	app := NewApp(backend)
	err = wails.Run(&options.App{
		Title:     "DARTS",
		Width:     1280,
		Height:    800,
		MinWidth:  960,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 245, G: 247, B: 251, A: 1},
		OnStartup:        app.startup,
		Bind: []interface{}{
			app,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
