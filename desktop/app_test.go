package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nyange33/darts/internal/httpapi"
	"github.com/nyange33/darts/internal/run"
	"github.com/nyange33/darts/internal/store"
)

func TestBadPhotoDoesNotCreateOrder(t *testing.T) {
	url, err := store.TestDatabaseURL()
	if err != nil {
		if store.IsUnavailable(err) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	t.Setenv("DATABASE_URL", url)
	t.Setenv("DARTS_CONFIG", filepath.Join(t.TempDir(), "missing.env"))
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("SHOP_KEY", "test-shop-key")
	t.Setenv("DARTS_ENV", "local")
	t.Setenv("DARTS_ADMIN_PASSWORD", "")
	t.Setenv("SERVER_URL", "")
	backend, err := run.Open()
	if err != nil {
		if store.IsUnavailable(err) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	defer backend.Store.Close()
	app := serveForTest(t, backend)
	unlock, err := backend.Store.LockAuth(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if err := backend.Store.ClearAuth(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := app.AdminSetup("correct-horse"); err != nil {
		t.Fatal(err)
	}
	digits := fmt.Sprintf("902%07d", time.Now().UnixNano()%10_000_000)
	phone := "+7 " + digits
	before, err := app.ListOrders(digits, "", "", 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = app.CreateOrder(store.CreateInput{
		ClientName: "Пётр", Phone: phone, Model: "Pixel", Fault: "батарея",
	}, "note.txt", base64.StdEncoding.EncodeToString([]byte("not an image")))
	if err == nil {
		t.Fatal("bad photo should fail")
	}
	after, err := app.ListOrders(digits, "", "", 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if after.Matched != before.Matched {
		t.Fatalf("order leaked: %d -> %d", before.Matched, after.Matched)
	}
	if strings.Contains(url, "/darts?") || strings.HasSuffix(strings.Split(url, "?")[0], "/darts") {
		t.Fatal("test ran against the main database name")
	}
}

func TestSettingsNeedAdmin(t *testing.T) {
	url, err := store.TestDatabaseURL()
	if err != nil {
		if store.IsUnavailable(err) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	t.Setenv("DATABASE_URL", url)
	t.Setenv("DARTS_CONFIG", filepath.Join(t.TempDir(), "missing.env"))
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("SHOP_KEY", "test-shop-key")
	t.Setenv("DARTS_ENV", "local")
	t.Setenv("DARTS_ADMIN_PASSWORD", "")
	t.Setenv("SERVER_URL", "http://127.0.0.1:8741")
	backend, err := run.Open()
	if err != nil {
		if store.IsUnavailable(err) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	unlock, err := backend.Store.LockAuth(context.Background())
	if err != nil {
		backend.Store.Close()
		t.Fatal(err)
	}
	defer backend.Store.Close()
	defer unlock()
	if err := backend.Store.ClearAuth(context.Background()); err != nil {
		t.Fatal(err)
	}
	app := NewApp(backend)
	if app.ServerURL() != "http://127.0.0.1:8741" {
		t.Fatal(app.ServerURL())
	}
	app.use(serveAPI(t, backend))
	if _, err := app.SaveSettings("DARTS", "#2F6FED", "ул. Ленина, 12"); err == nil || !strings.Contains(err.Error(), "администратор") {
		t.Fatal(err)
	}
	if err := app.AdminSetup("correct-horse"); err != nil {
		t.Fatal(err)
	}
	saved, err := app.SaveSettings("Цех", "#2F6FED", "ул. Ленина, 12")
	if err != nil || saved.Name != "Цех" {
		t.Fatal(err, saved.Name)
	}
	if err := app.AdminLogout(); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Reviews(); err == nil {
		t.Fatal("reviews opened after logout")
	}
}

func TestRepeatLoginDropsPreviousSession(t *testing.T) {
	url, err := store.TestDatabaseURL()
	if err != nil {
		if store.IsUnavailable(err) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	t.Setenv("DATABASE_URL", url)
	t.Setenv("DARTS_CONFIG", filepath.Join(t.TempDir(), "missing.env"))
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("SHOP_KEY", "test-shop-key")
	t.Setenv("DARTS_ENV", "local")
	t.Setenv("DARTS_ADMIN_PASSWORD", "")
	t.Setenv("SERVER_URL", "")
	backend, err := run.Open()
	if err != nil {
		if store.IsUnavailable(err) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	unlock, err := backend.Store.LockAuth(context.Background())
	if err != nil {
		backend.Store.Close()
		t.Fatal(err)
	}
	defer backend.Store.Close()
	defer unlock()
	if err := backend.Store.ClearAuth(context.Background()); err != nil {
		t.Fatal(err)
	}
	app := serveForTest(t, backend)
	ctx := context.Background()
	if err := app.AdminSetup("correct-horse"); err != nil {
		t.Fatal(err)
	}
	first := app.token
	if err := app.AdminLogin("correct-horse"); err != nil {
		t.Fatal(err)
	}
	second := app.token
	if first == "" || second == "" || first == second {
		t.Fatal("login did not replace the session")
	}
	if _, err := backend.Store.AccountByToken(ctx, first); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("previous session still valid", err)
	}
	if _, err := backend.Store.AccountByToken(ctx, second); err != nil {
		t.Fatal(err)
	}
	if err := app.AdminLogout(); err != nil {
		t.Fatal(err)
	}
	if app.token != "" {
		t.Fatal("token kept after logout")
	}
	if _, err := backend.Store.AccountByToken(ctx, second); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("logout left the session", err)
	}
}

func serveForTest(t *testing.T, backend *run.App) *App {
	t.Helper()
	app := NewApp(backend)
	app.use(serveAPI(t, backend))
	return app
}

func serveAPI(t *testing.T, backend *run.App) string {
	t.Helper()
	h := (&httpapi.Server{
		Store:           backend.Store,
		DataDir:         backend.DataDir,
		AllowAdminSetup: backend.AllowAdminSetup,
		Production:      backend.Production,
		TrustedProxies:  backend.TrustedProxies,
	}).Handler()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.URL
}
