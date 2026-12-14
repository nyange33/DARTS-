package httpapi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestUploadsExtraEdgeCases(t *testing.T) {
	dir := t.TempDir()
	up := filepath.Join(dir, "uploads")
	if err := os.MkdirAll(up, 0o755); err != nil {
		t.Fatal(err)
	}

	validJPG := append([]byte{0xFF, 0xD8, 0xFF}, []byte("jpeg-content-here")...)
	validPNG := append([]byte("\x89PNG\r\n\x1a\n"), []byte("png-content-here")...)
	validWebP := []byte("RIFF\x24\x00\x00\x00WEBPVP8 ...")
	badHeaderPNG := append([]byte("\x00\x00\x00\x00\x00\x00\x00\x00"), []byte("not-really-a-png")...)

	// Create valid files and weird extensions / headers
	if err := os.WriteFile(filepath.Join(up, "upper.JPG"), validJPG, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(up, "upper.PNG"), validPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(up, "badheader.png"), badHeaderPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(up, "noext"), validJPG, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(up, "bad.txt"), validJPG, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(up, "bad.html"), validJPG, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(up, "bad.svg"), validJPG, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(up, "bad.gif"), validJPG, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(up, "valid.webp"), validWebP, 0o644); err != nil {
		t.Fatal(err)
	}

	// Directory whose name ends in an image extension
	albumJpgDir := filepath.Join(up, "album.jpg")
	if err := os.MkdirAll(albumJpgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(albumJpgDir, "nested.jpg"), validJPG, 0o644); err != nil {
		t.Fatal(err)
	}

	outsideFile := filepath.Join(dir, "outside.jpg")
	if err := os.WriteFile(outsideFile, validJPG, 0o644); err != nil {
		t.Fatal(err)
	}

	// Symlinks
	symIn := filepath.Join(up, "sym_in.jpg")
	insideTarget := filepath.Join(up, "upper.JPG")
	if err := os.Symlink(insideTarget, symIn); err != nil {
		t.Logf("symlink creation not supported: %v", err)
	}

	symOut := filepath.Join(up, "sym_out.jpg")
	if err := os.Symlink(outsideFile, symOut); err != nil {
		t.Logf("symlink creation not supported: %v", err)
	}

	h := (&Server{DataDir: dir}).Handler()

	t.Run("Uppercase Extensions", func(t *testing.T) {
		for _, path := range []string{"/uploads/upper.JPG", "/uploads/upper.PNG"} {
			rec := do(h, http.MethodGet, path, "", nil)
			if rec.Code != http.StatusOK {
				t.Errorf("expected 200 for %s, got %d", path, rec.Code)
			}
		}
	})

	t.Run("Disallowed Extensions and Bad Headers", func(t *testing.T) {
		for _, path := range []string{
			"/uploads/noext",
			"/uploads/bad.txt",
			"/uploads/bad.html",
			"/uploads/bad.svg",
			"/uploads/bad.gif",
			"/uploads/badheader.png",
		} {
			rec := do(h, http.MethodGet, path, "", nil)
			if rec.Code != http.StatusNotFound {
				t.Errorf("expected 404 for %s, got %d", path, rec.Code)
			}
		}
	})

	t.Run("Directory Ending With Image Extension", func(t *testing.T) {
		for _, path := range []string{"/uploads/album.jpg", "/uploads/album.jpg/"} {
			rec := do(h, http.MethodGet, path, "", nil)
			if rec.Code != http.StatusNotFound {
				t.Errorf("expected 404 for extension-named directory path %s, got %d", path, rec.Code)
			}
		}
	})

	t.Run("Symlinks Lstat Handling", func(t *testing.T) {
		for _, path := range []string{"/uploads/sym_in.jpg", "/uploads/sym_out.jpg"} {
			if _, err := os.Lstat(filepath.Join(up, filepath.Base(path))); err != nil && os.IsNotExist(err) {
				t.Skip("symlinks not supported on this environment")
			}
			rec := do(h, http.MethodGet, path, "", nil)
			if rec.Code != http.StatusNotFound {
				t.Errorf("expected 404 for symlink path %s, got %d", path, rec.Code)
			}
		}
	})

	t.Run("Path Traversal Variants", func(t *testing.T) {
		traversals := []struct {
			rawPath string
			urlPath string
		}{
			{"/uploads/../outside.jpg", "/uploads/../outside.jpg"},
			{"/uploads/..%2f..%2foutside.jpg", "/uploads/..%2f..%2foutside.jpg"},
			{"/uploads/%2e%2e/outside.jpg", "/uploads/%2e%2e/outside.jpg"},
			{"/uploads/a/../../outside.jpg", "/uploads/a/../../outside.jpg"},
		}

		for _, tc := range traversals {
			req := httptest.NewRequest(http.MethodGet, tc.urlPath, nil)
			if tc.rawPath != "" {
				req.URL.RawPath = tc.rawPath
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code == http.StatusOK {
				t.Errorf("path traversal allowed for %s (RawPath: %s)", tc.urlPath, tc.rawPath)
			}
		}
	})

	t.Run("Backslash Paths", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/uploads", nil)
		req.URL.Path = "/uploads/..\\outside.jpg"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusOK {
			t.Errorf("backslash traversal allowed: got %d", rec.Code)
		}
	})
}
