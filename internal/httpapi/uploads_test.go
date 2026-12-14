package httpapi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUploadsServesImagesOnly(t *testing.T) {
	dir := t.TempDir()
	up := filepath.Join(dir, "uploads")
	sub := filepath.Join(up, "album")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	jpg := append([]byte{0xFF, 0xD8, 0xFF}, []byte("jpeg-body")...)
	png := append([]byte("\x89PNG\r\n\x1a\n"), []byte("png-body")...)
	webp := []byte("RIFF\x00\x00\x00\x00WEBP")
	if err := os.WriteFile(filepath.Join(up, "device.jpg"), jpg, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "cover.png"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(up, "mark.webp"), webp, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(up, "notes.txt"), []byte("secret-note"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(up, "fake.jpg"), []byte("<html>not-a-picture</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(up, "dir.jpg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(up, "dir.jpg", "hidden.png"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(dir, "outside.jpg")
	if err := os.WriteFile(outside, jpg, 0o644); err != nil {
		t.Fatal(err)
	}

	h := (&Server{DataDir: dir}).Handler()
	names := []string{"device.jpg", "cover.png", "notes.txt", "hidden.png", "secret-note", "outside.jpg"}

	for _, path := range []string{"/uploads", "/uploads/", "/uploads/album/", "/uploads/dir.jpg", "/uploads/dir.jpg/"} {
		rec := do(h, http.MethodGet, path, "", nil)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		for _, name := range names {
			if strings.Contains(body, name) {
				t.Fatalf("%s listed %s: %s", path, name, body)
			}
		}
	}

	ok := do(h, http.MethodGet, "/uploads/device.jpg", "", nil)
	if ok.Code != http.StatusOK || !strings.Contains(ok.Body.String(), "jpeg-body") {
		t.Fatalf("jpg: %d %s", ok.Code, ok.Body.String())
	}
	if ok.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal(ok.Header().Get("X-Content-Type-Options"))
	}
	if ct := ok.Header().Get("Content-Type"); !strings.Contains(ct, "image/jpeg") {
		t.Fatal(ct)
	}

	nested := do(h, http.MethodGet, "/uploads/album/cover.png", "", nil)
	if nested.Code != http.StatusOK || !strings.Contains(nested.Body.String(), "png-body") {
		t.Fatalf("png: %d %s", nested.Code, nested.Body.String())
	}
	web := do(h, http.MethodGet, "/uploads/mark.webp", "", nil)
	if web.Code != http.StatusOK {
		t.Fatalf("webp: %d %s", web.Code, web.Body.String())
	}
	for _, path := range []string{"/uploads/notes.txt", "/uploads/fake.jpg", "/uploads/missing.jpg"} {
		rec := do(h, http.MethodGet, path, "", nil)
		if rec.Code == http.StatusOK {
			t.Fatalf("%s was served: %s", path, rec.Body.String())
		}
	}

	head := do(h, http.MethodHead, "/uploads/", "", nil)
	if head.Code != http.StatusNotFound || strings.Contains(head.Body.String(), "device.jpg") {
		t.Fatalf("head listing: %d %s", head.Code, head.Body.String())
	}

	req := httptest.NewRequest(http.MethodGet, "/uploads/../../outside.jpg", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code == http.StatusOK || strings.Contains(rec.Body.String(), "jpeg-body") {
		t.Fatalf("traversal: %d %s", rec.Code, rec.Body.String())
	}
}

func TestUploadsRejectsSymlinkDirectory(t *testing.T) {
	dir := t.TempDir()
	up := filepath.Join(dir, "uploads")
	secret := filepath.Join(dir, "secret")
	inside := filepath.Join(up, "album")
	if err := os.MkdirAll(up, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(secret, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	jpg := append([]byte{0xFF, 0xD8, 0xFF}, []byte("outside-jpeg")...)
	if err := os.WriteFile(filepath.Join(secret, "leak.jpg"), jpg, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "leak.jpg"), jpg, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inside, "ok.jpg"), jpg, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(up, "lnk")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir, filepath.Join(up, "lnk2")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(inside, filepath.Join(up, "inner")); err != nil {
		t.Fatal(err)
	}

	h := (&Server{DataDir: dir}).Handler()
	for _, path := range []string{"/uploads/lnk/leak.jpg", "/uploads/lnk2/leak.jpg"} {
		rec := do(h, http.MethodGet, path, "", nil)
		if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "outside-jpeg") {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
	}
	kept := do(h, http.MethodGet, "/uploads/inner/ok.jpg", "", nil)
	if kept.Code != http.StatusOK || !strings.Contains(kept.Body.String(), "outside-jpeg") {
		t.Fatalf("symlink inside uploads: %d %s", kept.Code, kept.Body.String())
	}
}
