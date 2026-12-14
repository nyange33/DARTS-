//go:build !windows

package main

import "log"

func reportStartError(err error) {
	log.Fatal(err)
}
