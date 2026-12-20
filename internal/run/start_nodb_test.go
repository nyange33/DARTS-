package run

import (
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestStartWithoutDatabaseServesHealth(t *testing.T) {
	t.Setenv("DARTS_ENV", "local")
	t.Setenv("DARTS_CONFIG", filepath.Join(t.TempDir(), "missing.env"))
	t.Setenv("POSTGRES_PASSWORD", "local-test")
	t.Setenv("DATABASE_URL", "postgres://darts:local-test@127.0.0.1:1/darts?sslmode=disable")
	t.Setenv("TRUSTED_PROXIES", "")
	t.Setenv("DARTS_ADMIN_PASSWORD", "")
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("SERVER_URL", "")
	t.Setenv("ADDR", "127.0.0.1:0")

	app := Start()
	defer app.Close()
	if app.Store != nil {
		t.Fatal("store opened against a closed port")
	}
	if app.DBError == "" {
		t.Fatal("missing reason")
	}
	if strings.Contains(app.DBError, "local-test") {
		t.Fatal(app.DBError)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	app.Addr = ln.Addr().String()
	done := make(chan error, 1)
	go func() {
		done <- app.Serve(ln, fstest.MapFS{"index.html": {Data: []byte("ok")}})
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	})

	var resp *http.Response
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		resp, err = http.Get("http://" + ln.Addr().String() + "/api/health")
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("health %d %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), `"db":"down"`) {
		t.Fatal(string(body))
	}

	login, err := http.Get("http://" + ln.Addr().String() + "/api/admin/status")
	if err != nil {
		t.Fatal(err)
	}
	defer login.Body.Close()
	if login.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status %d", login.StatusCode)
	}
}

func TestStartProductionEmptyPasswordDoesNotPanic(t *testing.T) {
	t.Setenv("DARTS_ENV", "production")
	t.Setenv("DARTS_CONFIG", filepath.Join(t.TempDir(), "missing.env"))
	t.Setenv("POSTGRES_PASSWORD", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("TRUSTED_PROXIES", "")
	t.Setenv("DARTS_ADMIN_PASSWORD", "")
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("ADDR", "127.0.0.1:0")

	app := Start()
	defer app.Close()
	if app.Store != nil {
		t.Fatal("production started without a password")
	}
	if !strings.Contains(app.DBError, "POSTGRES_PASSWORD") && !strings.Contains(app.DBError, "пароль") {
		t.Fatal(app.DBError)
	}
	if strings.Contains(strings.ToLower(app.DBError), "password=") {
		t.Fatal(app.DBError)
	}
}
