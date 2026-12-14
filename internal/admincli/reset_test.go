package admincli

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadPasswordFromPipe(t *testing.T) {
	var out bytes.Buffer
	got, err := ReadPassword(strings.NewReader("correct-horse\n"), &out, -1)
	if err != nil {
		t.Fatal(err)
	}
	if got != "correct-horse" {
		t.Fatal(got)
	}
	if strings.Contains(out.String(), "correct-horse") {
		t.Fatal("password echoed")
	}
}

func TestResetRejectsPlaceholderInProduction(t *testing.T) {
	t.Setenv("DARTS_ENV", "production")
	t.Setenv("DARTS_CONFIG", filepath.Join(t.TempDir(), "missing.env"))
	t.Setenv("POSTGRES_PASSWORD", "")
	t.Setenv("DATABASE_URL", "postgres://darts:secret@127.0.0.1:5432/darts_test?sslmode=disable")
	t.Setenv("DARTS_ADMIN_PASSWORD", "")
	var out bytes.Buffer
	code := ResetFrom(strings.NewReader("change-me-admin\n"), &out, -1)
	if code == 0 || !strings.Contains(out.String(), "заглушка") {
		t.Fatal(code, out.String())
	}
}

func TestReadPasswordEmpty(t *testing.T) {
	_, err := ReadPassword(strings.NewReader(""), ioDiscard{}, -1)
	if err == nil {
		t.Fatal("empty stdin accepted")
	}
}

type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) { return len(p), nil }
