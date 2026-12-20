package run

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nyange33/darts/internal/store"
)

func TestOpenProductionNeedsPassword(t *testing.T) {
	t.Setenv("DARTS_ENV", "production")
	t.Setenv("DARTS_CONFIG", filepath.Join(t.TempDir(), "missing.env"))
	t.Setenv("POSTGRES_PASSWORD", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("TRUSTED_PROXIES", "")
	t.Setenv("DARTS_ADMIN_PASSWORD", "")
	_, err := Open()
	if err == nil || !strings.Contains(err.Error(), "POSTGRES_PASSWORD") {
		t.Fatal(err)
	}
}

func TestAdminEnvInitializesOnce(t *testing.T) {
	url, err := store.TestDatabaseURL()
	if err != nil {
		if store.IsUnavailable(err) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	ctx := context.Background()
	st, err := store.Open(ctx, url)
	if err != nil {
		if store.IsUnavailable(err) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	unlock, err := st.LockAuth(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unlock)
	if err := st.ClearAuth(ctx); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DATABASE_URL", url)
	t.Setenv("DARTS_CONFIG", filepath.Join(t.TempDir(), "missing.env"))
	t.Setenv("DARTS_ENV", "local")
	t.Setenv("DARTS_ADMIN_PASSWORD", "first-pass-1")
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("SHOP_KEY", "test-shop-key")
	t.Setenv("SERVER_URL", "http://192.0.2.1:8741")
	t.Setenv("POSTGRES_PASSWORD", "")

	app, err := Open()
	if err != nil {
		if store.IsUnavailable(err) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	app.Store.Close()
	if app.ServerURL != "http://192.0.2.1:8741" || !app.AllowAdminSetup {
		t.Fatalf("plumbing: %+v", app.ServerURL)
	}
	if _, err := st.CheckAdminPassword(ctx, "first-pass-1"); err != nil {
		t.Fatal(err)
	}

	t.Setenv("DARTS_ADMIN_PASSWORD", "second-pass-2")
	t.Setenv("DATA_DIR", t.TempDir())
	app2, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	app2.Store.Close()
	if _, err := st.CheckAdminPassword(ctx, "second-pass-2"); !errors.Is(err, store.ErrBadPassword) {
		t.Fatal("env replaced the existing password", err)
	}
	if _, err := st.CheckAdminPassword(ctx, "first-pass-1"); err != nil {
		t.Fatal(err)
	}
}

func TestProductionRejectsPlaceholderAdmin(t *testing.T) {
	t.Setenv("DARTS_ENV", "production")
	t.Setenv("DARTS_CONFIG", filepath.Join(t.TempDir(), "missing.env"))
	t.Setenv("POSTGRES_PASSWORD", "real-secret")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("DARTS_ADMIN_PASSWORD", "change-me-admin")
	_, err := Open()
	if err == nil || !strings.Contains(err.Error(), "заглушка") {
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
