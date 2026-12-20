package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/nyange33/darts/internal/config"
)

func logDir() string {
	dir := config.Load().DataDir
	if strings.TrimSpace(dir) == "" {
		dir = "data"
	}
	return filepath.Join(dir, "logs")
}

func writeCrashLog(where string, rec any) {
	dir := logDir()
	_ = os.MkdirAll(dir, 0o755)
	f, err := os.OpenFile(filepath.Join(dir, "darts.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s: %v\n%s\n", time.Now().Format(time.RFC3339), where, rec, debug.Stack())
}

func recoverBound(method string, err *error) {
	if rec := recover(); rec != nil {
		writeCrashLog(method, rec)
		if err != nil {
			*err = fmt.Errorf("внутренняя ошибка, подробности в data/logs/darts.log")
			return
		}
		panic(rec)
	}
}

func logPanic(method string) {
	recoverBound(method, nil)
}
