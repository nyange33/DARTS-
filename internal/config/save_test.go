package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestSaveConnectionWritesFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.env")
	original := "# keep\nPOSTGRES_USER=old\nPOSTGRES_PASSWORD=old-secret\nDATA_DIR=data\n"
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DARTS_CONFIG", path)
	t.Setenv("DATABASE_URL", "")
	t.Setenv("POSTGRES_USER", "")
	t.Setenv("POSTGRES_PASSWORD", "")
	t.Setenv("POSTGRES_DB", "")
	t.Setenv("DB_HOST", "")
	t.Setenv("DB_PORT", "")
	t.Setenv("SERVER_URL", "")
	t.Setenv("DARTS_ENV", "")

	if err := SaveConnection(ConnSettings{
		Host: "10.0.0.8", Port: "5433", User: "мастер", Password: "p@ss word", Name: "shop", ServerURL: "http://192.168.0.10:8741",
	}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "# keep") || !strings.Contains(text, "DATA_DIR=data") {
		t.Fatal(text)
	}
	if strings.Contains(text, "old-secret") {
		t.Fatal("old password kept")
	}
	cfg := Load()
	if cfg.Host != "10.0.0.8" || cfg.Port != "5433" || cfg.User != "мастер" || cfg.Name != "shop" {
		t.Fatalf("%+v", cfg)
	}
	if cfg.Password != "p@ss word" {
		t.Fatal("password not saved")
	}
	if cfg.ServerURL != "http://192.168.0.10:8741" {
		t.Fatal(cfg.ServerURL)
	}
}

func TestParseUTF16Config(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.env")
	body := "POSTGRES_USER=darts\nPOSTGRES_PASSWORD=secret\nCOMPANY_NAME=Мастерская\n"
	u16 := utf16.Encode([]rune(body))
	raw := []byte{0xFF, 0xFE}
	for _, c := range u16 {
		raw = append(raw, byte(c), byte(c>>8))
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DARTS_CONFIG", path)
	t.Setenv("POSTGRES_PASSWORD", "")
	t.Setenv("POSTGRES_USER", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("COMPANY_NAME", "")
	cfg := Load()
	if cfg.Password != "secret" || cfg.CompanyName != "Мастерская" {
		t.Fatalf("%+v", cfg)
	}
}

func TestBannerReasonHidesPassword(t *testing.T) {
	cfg := Config{User: "darts", Password: "s3cret-value", Name: "darts", Host: "127.0.0.1", Port: "5432", DatabaseURL: "postgres://darts:s3cret-value@127.0.0.1:5432/darts"}
	text := BannerReason(errString("failed to connect to postgres://darts:s3cret-value@127.0.0.1:5432/darts"), cfg)
	if strings.Contains(text, "s3cret-value") || strings.Contains(text, "postgres://") {
		t.Fatal(text)
	}
	if !strings.Contains(text, "127.0.0.1") {
		t.Fatal(text)
	}
	plain := BannerReason(errString("не задан пароль базы: укажите POSTGRES_PASSWORD в config.env или в окружении, либо пароль в DATABASE_URL"), cfg)
	if !strings.Contains(plain, "POSTGRES_PASSWORD") {
		t.Fatal(plain)
	}
}

func TestLocalServerURL(t *testing.T) {
	if !LocalServerURL("") || !LocalServerURL("http://127.0.0.1:8741") || !LocalServerURL("http://localhost:8741") {
		t.Fatal("local")
	}
	if LocalServerURL("https://shop.example") {
		t.Fatal("remote treated as local")
	}
}
