//go:build !windows

package main

import (
	"log"

	"github.com/nyange33/darts/internal/config"
)

func reportStartError(err error) {
	log.Fatal(config.ConnectionErrorText(err, config.Load()))
}
