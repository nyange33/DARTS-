package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nyange33/darts/internal/config"
	"github.com/nyange33/darts/internal/run"
)

func TestSaveConnectionSettingsReconnectsWithoutPasswordLeak(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.env")
	if err := os.WriteFile(path, []byte("POSTGRES_PASSWORD=old-secret\nDB_HOST=127.0.0.1\nDB_PORT=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DARTS_CONFIG", path)
	t.Setenv("DARTS_ENV", "local")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("POSTGRES_PASSWORD", "")
	t.Setenv("POSTGRES_USER", "")
	t.Setenv("POSTGRES_DB", "")
	t.Setenv("DB_HOST", "")
	t.Setenv("DB_PORT", "")
	t.Setenv("SERVER_URL", "")
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("ADDR", "127.0.0.1:0")
	t.Setenv("TRUSTED_PROXIES", "")
	t.Setenv("DARTS_ADMIN_PASSWORD", "")

	backend := run.Start()
	defer backend.Close()
	app := NewApp(backend)
	st, err := app.SaveConnectionSettings("127.0.0.1", "1", "darts", "new-secret", "darts", "")
	if err != nil {
		t.Fatal(err)
	}
	if st.OK {
		t.Fatal("connected to a closed port")
	}
	if strings.Contains(st.Reason, "new-secret") || strings.Contains(st.Reason, "old-secret") {
		t.Fatal(st.Reason)
	}
	cfg := config.Load()
	if cfg.Password != "new-secret" || cfg.Port != "1" {
		t.Fatalf("%+v", cfg)
	}
	got := app.ConnectionSettings()
	if got.Password != "new-secret" {
		t.Fatal("settings form lost the password")
	}
}

func TestConnectionStatusWithoutDatabase(t *testing.T) {
	t.Setenv("DARTS_CONFIG", filepath.Join(t.TempDir(), "missing.env"))
	t.Setenv("DARTS_ENV", "local")
	t.Setenv("DATABASE_URL", "postgres://darts:hidden-pass@127.0.0.1:1/darts?sslmode=disable")
	t.Setenv("POSTGRES_PASSWORD", "")
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("SERVER_URL", "http://127.0.0.1:8741")
	t.Setenv("TRUSTED_PROXIES", "")
	backend := run.Start()
	defer backend.Close()
	app := NewApp(backend)
	st := app.ConnectionStatus()
	if st.OK {
		t.Fatal("expected down")
	}
	if st.Reason == "" || strings.Contains(st.Reason, "hidden-pass") {
		t.Fatal(st.Reason)
	}
}
