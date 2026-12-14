package main

import (
	"embed"
	"io/fs"
	"log"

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
	go func() {
		if err := backend.Listen(site); err != nil {
			log.Println(err)
		}
	}()

	app := NewApp(backend)
	err = wails.Run(&options.App{
		Title:     "Поток",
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
