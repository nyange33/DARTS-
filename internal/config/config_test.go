package config

import (
	"net/url"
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
	t.Setenv("DARTS_ADMIN_PASSWORD", "")
	t.Setenv("SERVER_URL", "")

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

	t.Setenv("DARTS_ENV", "production")
	prod := Load()
	if prod.DatabaseURL != "postgres://darts:123@127.0.0.1:5432/darts?sslmode=disable" {
		t.Fatal(prod.DatabaseURL)
	}
}

func TestLoadHasNoBuiltInPassword(t *testing.T) {
	t.Setenv("DARTS_CONFIG", filepath.Join(t.TempDir(), "missing.env"))
	t.Setenv("DARTS_ENV", "")
	t.Setenv("POSTGRES_PASSWORD", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("DARTS_ADMIN_PASSWORD", "")
	t.Setenv("SERVER_URL", "")
	cfg := Load()
	if cfg.Password != "" {
		t.Fatalf("password defaulted to %q", cfg.Password)
	}
	if cfg.ServerURL != "http://127.0.0.1:8741" || cfg.Env != "local" || cfg.AdminPassword != "" {
		t.Fatalf("defaults: %+v", cfg)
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

func TestFileEnvProductionRequiresPassword(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.env")
	if err := os.WriteFile(path, []byte("DARTS_ENV=production\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DARTS_CONFIG", path)
	t.Setenv("DARTS_ENV", "")
	t.Setenv("POSTGRES_PASSWORD", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("DARTS_ADMIN_PASSWORD", "")
	cfg := Load()
	if !cfg.Production() {
		t.Fatal(cfg.Env)
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("file DARTS_ENV=production started without a database password")
	}
}

func TestAdminPasswordIsNotADatabasePassword(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.env")
	body := "DARTS_ADMIN_PASSWORD=correct-horse\nSERVER_URL=http://shop.example\nPOSTGRES_PASSWORD=999\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DARTS_CONFIG", path)
	t.Setenv("DARTS_ENV", "")
	t.Setenv("DARTS_ADMIN_PASSWORD", "")
	t.Setenv("SERVER_URL", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("POSTGRES_PASSWORD", "")
	cfg := Load()
	if cfg.AdminPassword != "correct-horse" || cfg.ServerURL != "http://shop.example" {
		t.Fatal(cfg.AdminPassword, cfg.ServerURL)
	}
	if strings.Contains(cfg.DatabaseURL, "correct-horse") {
		t.Fatal(cfg.DatabaseURL)
	}
	if strings.Contains(redactSecrets("driver correct-horse failed", cfg), "correct-horse") {
		t.Fatal("admin password leaked")
	}
}

func TestProductionRejectsPlaceholderDatabasePassword(t *testing.T) {
	t.Setenv("DARTS_ENV", "production")
	t.Setenv("DARTS_CONFIG", filepath.Join(t.TempDir(), "missing.env"))
	t.Setenv("POSTGRES_PASSWORD", "change-me")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("DARTS_ADMIN_PASSWORD", "")
	err := Load().Validate()
	if err == nil || !strings.Contains(err.Error(), "заглушка") {
		t.Fatal(err)
	}
	t.Setenv("POSTGRES_PASSWORD", "")
	t.Setenv("DATABASE_URL", "postgres://darts:change-me-admin@127.0.0.1:5432/darts?sslmode=disable")
	err = Load().Validate()
	if err == nil || !strings.Contains(err.Error(), "заглушка") {
		t.Fatal(err)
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
	errText := "failed to connect to `" + cfg.DatabaseURL + "`: driver-phrase-xyz password=" + cfg.Password
	text := ConnectionErrorText(errString(errText), cfg)
	if strings.Contains(text, "s3cret-value") || strings.Contains(text, "driver-phrase-xyz") || strings.Contains(text, cfg.DatabaseURL) {
		t.Fatal(text)
	}
	if !strings.Contains(text, cfg.User) || !strings.Contains(text, cfg.Name) || !strings.Contains(text, cfg.Host) || !strings.Contains(text, cfg.Port) {
		t.Fatal(text)
	}
	plain := redactSecrets("connection refused", Config{})
	if plain != "connection refused" {
		t.Fatal(plain)
	}
}

func TestRedactEncodedPasswordAndAtSign(t *testing.T) {
	pw := "p@ssword"
	cfg := Config{User: "darts", Password: pw, Name: "darts", Host: "db.example", Port: "5432"}
	cfg.DatabaseURL = urlFor(cfg)
	if !strings.Contains(cfg.DatabaseURL, "p%40ssword") {
		t.Fatal(cfg.DatabaseURL)
	}
	msg := "driver " + cfg.DatabaseURL + " query " + url.QueryEscape(pw) + " path " + url.PathEscape(pw)
	got := redactSecrets(msg, cfg)
	for _, leak := range []string{pw, "p%40ssword", "ssword", url.QueryEscape(pw), url.PathEscape(pw)} {
		if strings.Contains(got, leak) {
			t.Fatalf("leaked %q in %s", leak, got)
		}
	}
	if !strings.Contains(got, "db.example") {
		t.Fatal(got)
	}

	raw := "connect postgres://darts:p@ssword@db.example:5432/darts"
	got = redactSecrets(raw, cfg)
	if strings.Contains(got, pw) || strings.Contains(got, "ssword") {
		t.Fatal(got)
	}
	if !strings.Contains(got, "db.example:5432") {
		t.Fatal(got)
	}
}

func TestRedactShortPasswordDoesNotCorrupt(t *testing.T) {
	msg := "connection refused to port 5432, attempt 12"
	if got := redactSecrets(msg, Config{Password: "12"}); got != msg {
		t.Fatal(got)
	}
	if got := redactSecrets("password=12 failed", Config{Password: "12"}); strings.Contains(got, "12") {
		t.Fatal(got)
	}
	got := redactSecrets("postgres://darts:a@b@127.0.0.1:5432/darts", Config{Password: "a@b"})
	if strings.Contains(got, "a@b") || strings.Contains(got, "b@127") {
		t.Fatal(got)
	}
	if !strings.Contains(got, "127.0.0.1:5432") {
		t.Fatal(got)
	}
	got = redactSecrets("postgres://darts:a%40b@127.0.0.1/db", Config{Password: "a@b"})
	if strings.Contains(got, "a%40b") || strings.Contains(got, "a@b") {
		t.Fatal(got)
	}
	if !strings.Contains(got, "127.0.0.1") {
		t.Fatal(got)
	}
}

type errString string

func (e errString) Error() string { return string(e) }
