package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/nyange33/darts/internal/store"
)

func TestDeleteImageRemovesFileAndMissingIs404(t *testing.T) {
	st, err := store.OpenTest(context.Background())
	if err != nil {
		if store.IsUnavailable(err) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	dir := t.TempDir()
	up := filepath.Join(dir, "uploads")
	if err := os.MkdirAll(up, 0o755); err != nil {
		t.Fatal(err)
	}
	resetAttempts()
	h := (&Server{Store: st, DataDir: dir, AllowAdminSetup: true}).Handler()
	cookie := asAdmin(t, st, h)

	jpg := append([]byte{0xFF, 0xD8, 0xFF}, []byte("jpeg-body-for-delete")...)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "hall.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(jpg); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/shop/images?kind=gallery&label=зал", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	var images []store.SiteImage
	if err := json.Unmarshal(rec.Body.Bytes(), &images); err != nil || len(images) == 0 {
		t.Fatalf("images: %v %s", err, rec.Body.String())
	}
	name := filepath.Base(images[0].URL)
	if _, err := os.Stat(filepath.Join(up, name)); err != nil {
		t.Fatal(err)
	}
	del := do(h, http.MethodDelete, "/api/shop/images/"+images[0].ID, "", cookie)
	if del.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", del.Code, del.Body.String())
	}
	if _, err := os.Stat(filepath.Join(up, name)); !os.IsNotExist(err) {
		t.Fatal("file stayed on disk")
	}
	missing := do(h, http.MethodDelete, "/api/shop/images/"+uuid.NewString(), "", cookie)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing delete: %d %s", missing.Code, missing.Body.String())
	}
}

func TestUndoStatusEndpoint(t *testing.T) {
	st, h := testServer(t)
	cookie := asAdmin(t, st, h)
	created := do(h, http.MethodPost, "/api/shop/orders", `{
		"clientName":"Откат","phone":"+7 900 444-55-66","model":"Undo","fault":"клик"
	}`, cookie)
	if created.Code != http.StatusOK {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	var order store.Order
	if err := json.Unmarshal(created.Body.Bytes(), &order); err != nil {
		t.Fatal(err)
	}
	moved := do(h, http.MethodPost, "/api/shop/orders/"+order.ID+"/status", `{"status":"Диагностика"}`, cookie)
	if moved.Code != http.StatusOK {
		t.Fatalf("status: %d %s", moved.Code, moved.Body.String())
	}
	undo := do(h, http.MethodPost, "/api/shop/orders/"+order.ID+"/undo-status", `{}`, cookie)
	if undo.Code != http.StatusOK {
		t.Fatalf("undo: %d %s", undo.Code, undo.Body.String())
	}
	if err := json.Unmarshal(undo.Body.Bytes(), &order); err != nil {
		t.Fatal(err)
	}
	if order.Status != "Принят" {
		t.Fatalf("status after undo: %s", order.Status)
	}
}
