package run

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenProductionNeedsPassword(t *testing.T) {
	t.Setenv("DARTS_ENV", "production")
	t.Setenv("DARTS_CONFIG", filepath.Join(t.TempDir(), "missing.env"))
	t.Setenv("POSTGRES_PASSWORD", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("TRUSTED_PROXIES", "")
	_, err := Open()
	if err == nil || !strings.Contains(err.Error(), "POSTGRES_PASSWORD") {
		t.Fatal(err)
	}
}

func TestOpenRejectsBadTrustedProxies(t *testing.T) {
	t.Setenv("DARTS_ENV", "")
	t.Setenv("DARTS_CONFIG", filepath.Join(t.TempDir(), "missing.env"))
	t.Setenv("POSTGRES_PASSWORD", "local-test")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("TRUSTED_PROXIES", "not-a-proxy")
	_, err := Open()
	if err == nil || !strings.Contains(err.Error(), "TRUSTED_PROXIES") {
		t.Fatal(err)
	}
}
