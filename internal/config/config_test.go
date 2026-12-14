package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadFileAndEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.env")
	body := "POSTGRES_USER=darts\nPOSTGRES_PASSWORD=999\nPOSTGRES_DB=darts\nDB_HOST=127.0.0.1\nDB_PORT=5432\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DARTS_CONFIG", path)
	t.Setenv("DARTS_ENV", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("POSTGRES_USER", "")
	t.Setenv("POSTGRES_PASSWORD", "")
	t.Setenv("POSTGRES_DB", "")
	t.Setenv("DB_HOST", "")
	t.Setenv("DB_PORT", "")
	t.Setenv("ADDR", "")
	t.Setenv("DATA_DIR", "")
	t.Setenv("TRUSTED_PROXIES", "")

	fromFile := Load()
	if fromFile.Password != "999" || fromFile.User != "darts" {
		t.Fatalf("file: %+v", fromFile)
	}
	if fromFile.DatabaseURL != "postgres://darts:999@127.0.0.1:5432/darts?sslmode=disable" {
		t.Fatal(fromFile.DatabaseURL)
	}

	t.Setenv("POSTGRES_PASSWORD", "123")
	fromEnv := Load()
	if fromEnv.Password != "123" {
		t.Fatalf("env override: %+v", fromEnv)
	}
	if fromEnv.DatabaseURL != "postgres://darts:123@127.0.0.1:5432/darts?sslmode=disable" {
		t.Fatal(fromEnv.DatabaseURL)
	}
}

func TestLoadHasNoBuiltInPassword(t *testing.T) {
	t.Setenv("DARTS_CONFIG", filepath.Join(t.TempDir(), "missing.env"))
	t.Setenv("DARTS_ENV", "")
	t.Setenv("POSTGRES_PASSWORD", "")
	t.Setenv("DATABASE_URL", "")
	cfg := Load()
	if cfg.Password != "" {
		t.Fatalf("password defaulted to %q", cfg.Password)
	}
}

func TestTrustedProxiesFromFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.env")
	body := "TRUSTED_PROXIES=10.0.0.1, 192.168.0.0/16\nPOSTGRES_PASSWORD=999\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DARTS_CONFIG", path)
	t.Setenv("TRUSTED_PROXIES", "")
	cfg := Load()
	if cfg.TrustedProxies != "10.0.0.1, 192.168.0.0/16" {
		t.Fatal(cfg.TrustedProxies)
	}
	t.Setenv("TRUSTED_PROXIES", "127.0.0.1")
	if got := Load().TrustedProxies; got != "127.0.0.1" {
		t.Fatal(got)
	}
}

func TestProductionRequiresPassword(t *testing.T) {
	t.Setenv("DARTS_ENV", "production")
	t.Setenv("DARTS_CONFIG", filepath.Join(t.TempDir(), "missing.env"))
	t.Setenv("POSTGRES_PASSWORD", "")
	t.Setenv("DATABASE_URL", "")
	cfg := Load()
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "POSTGRES_PASSWORD") {
		t.Fatal(err)
	}

	t.Setenv("DATABASE_URL", "postgres://darts:secret@127.0.0.1:5432/darts?sslmode=disable")
	if err := Load().Validate(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DATABASE_URL", "")
	t.Setenv("POSTGRES_PASSWORD", "secret")
	if err := Load().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestConnectionErrorHidesPassword(t *testing.T) {
	cfg := Config{
		User:        "darts",
		Password:    "s3cret-value",
		Name:        "darts",
		Host:        "127.0.0.1",
		Port:        "5432",
		DatabaseURL: "postgres://darts:s3cret-value@127.0.0.1:5432/darts?sslmode=disable",
	}
	errText := "failed to connect to `" + cfg.DatabaseURL + "`: password=" + cfg.Password
	text := ConnectionErrorText(errString(errText), cfg)
	if strings.Contains(text, "s3cret-value") || strings.Contains(text, cfg.DatabaseURL) {
		t.Fatal(text)
	}
	if !strings.Contains(text, cfg.User) || !strings.Contains(text, cfg.Name) || !strings.Contains(text, cfg.Port) {
		t.Fatal(text)
	}
	plain := redactSecrets("connection refused", Config{})
	if plain != "connection refused" {
		t.Fatal(plain)
	}
}

type errString string

func (e errString) Error() string { return string(e) }
