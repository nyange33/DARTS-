//go:build !windows

package main

import (
	"log"

	"github.com/nyange33/darts/internal/config"
)

func reportStartError(err error) {
	reportError(config.ConnectionErrorText(err, config.Load()))
}

func reportError(text string) {
	log.Fatal(text)
}
