package main

import (
	"encoding/base64"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	backend, err := run.Open()
	if err != nil {
		if store.IsUnavailable(err) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	defer backend.Store.Close()
	app := NewApp(backend)
	digits := fmt.Sprintf("902%07d", time.Now().UnixNano()%10_000_000)
	phone := "+7 " + digits
	before, err := app.ListOrders(digits, "", 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = app.CreateOrder(store.CreateInput{
		ClientName: "Пётр", Phone: phone, Model: "Pixel", Fault: "батарея",
	}, "note.txt", base64.StdEncoding.EncodeToString([]byte("not an image")))
	if err == nil {
		t.Fatal("bad photo should fail")
	}
	after, err := app.ListOrders(digits, "", 20, 0)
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
