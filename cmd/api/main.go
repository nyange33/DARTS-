package main

import (
	"io/fs"
	"log"

	"github.com/nyange33/darts/internal/config"
	"github.com/nyange33/darts/internal/run"
	"github.com/nyange33/darts/internal/siteassets"
)

func main() {
	app, err := run.Open()
	if err != nil {
		log.Fatal(config.ConnectionErrorText(err, config.Load()))
	}
	defer app.Store.Close()
	root, err := fs.Sub(siteassets.FS, "dist")
	if err != nil {
		log.Fatal(err)
	}
	if err := app.Listen(root); err != nil {
		log.Fatal(err)
	}
}
