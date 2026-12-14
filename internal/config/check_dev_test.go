//go:build !production

package config

import (
	"path/filepath"
	"testing"
)

func TestLocalAllowsEmptyPassword(t *testing.T) {
	t.Setenv("DARTS_ENV", "")
	t.Setenv("DARTS_CONFIG", filepath.Join(t.TempDir(), "missing.env"))
	t.Setenv("POSTGRES_PASSWORD", "")
	t.Setenv("DATABASE_URL", "")
	cfg := Load()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if passwordRequired() {
		t.Fatal("local build required a password")
	}
}
