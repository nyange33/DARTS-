package main

import (
	"fmt"
	"os"

	"github.com/nyange33/darts/internal/admincli"
	"github.com/nyange33/darts/internal/run"
)

func main() {
	args := os.Args[1:]
	if len(args) == 0 || args[0] == "serve" {
		run.RunSite()
		return
	}
	if args[0] == "admin" {
		os.Exit(admincli.Run(args[1:]))
	}
	fmt.Fprintln(os.Stderr, "команды: darts serve | darts admin reset-password")
	os.Exit(2)
}
