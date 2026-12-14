package run

import (
	"net"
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

func TestBindBusyPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	app := &App{Addr: ln.Addr().String()}
	if _, err := app.Bind(); err == nil {
		t.Fatal("занятый порт принят")
	}
}

func TestListenErrorText(t *testing.T) {
	text := ListenErrorText("127.0.0.1:8741", errBusy("bind: address already in use"))
	if !strings.Contains(text, "127.0.0.1:8741") || !strings.Contains(text, "не запускается") {
		t.Fatal(text)
	}
	if strings.Contains(text, "базу") {
		t.Fatal(text)
	}
}

type errBusy string

func (e errBusy) Error() string { return string(e) }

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
