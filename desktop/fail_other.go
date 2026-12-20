//go:build !windows

package main

import (
	"log"

	"github.com/nyange33/darts/internal/run"
)

func reportStartError(err error) {
	reportError(run.FormatOpenError(err))
}

func reportError(text string) {
	log.Fatal(text)
}
