package config

import (
	"os"
	"path/filepath"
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
	t.Setenv("DATABASE_URL", "")
	t.Setenv("POSTGRES_PASSWORD", "")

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
