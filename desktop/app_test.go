package main

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/nyange33/darts/internal/run"
	"github.com/nyange33/darts/internal/store"
)

func TestBadPhotoDoesNotCreateOrder(t *testing.T) {
	backend, err := run.Open()
	if err != nil {
		if strings.Contains(err.Error(), "connect") {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	defer backend.Store.Close()
	app := NewApp(backend)
	before, err := app.ListOrders("")
	if err != nil {
		t.Fatal(err)
	}
	_, err = app.CreateOrder(store.CreateInput{
		ClientName: "Пётр", Phone: "+7 900 555-66-77", Model: "Pixel", Fault: "батарея",
	}, "note.txt", base64.StdEncoding.EncodeToString([]byte("not an image")))
	if err == nil {
		t.Fatal("bad photo should fail")
	}
	after, err := app.ListOrders("")
	if err != nil {
		t.Fatal(err)
	}
	if after.Counts.Total != before.Counts.Total {
		t.Fatalf("order leaked: %d -> %d", before.Counts.Total, after.Counts.Total)
	}
}
