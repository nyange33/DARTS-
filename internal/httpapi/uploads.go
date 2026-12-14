package httpapi

import (
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/nyange33/darts/internal/files"
)

// serveUpload отдаёт существующий файл картинки. Каталог не открывается списком.
func (s *Server) serveUpload(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/uploads" || strings.HasSuffix(r.URL.Path, "/") {
		http.NotFound(w, r)
		return
	}
	rel := strings.TrimPrefix(r.URL.Path, "/uploads/")
	rel = strings.TrimPrefix(path.Clean("/"+rel), "/")
	if rel == "" || rel == "." || strings.Contains(rel, "..") {
		http.NotFound(w, r)
		return
	}
	ext, ok := imageExt(rel)
	if !ok {
		http.NotFound(w, r)
		return
	}
	root, err := filepath.Abs(filepath.Join(s.DataDir, "uploads"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	full, err := filepath.Abs(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil || !withinDir(root, full) {
		http.NotFound(w, r)
		return
	}
	info, err := os.Lstat(full)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	// Lstat не смотрит промежуточные симлинки: uploads/lnk/leak.jpg,
	// где lnk — ссылка на каталог снаружи, иначе выглядит как обычный файл.
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	resolved, err := filepath.EvalSymlinks(full)
	if err != nil || !withinResolved(resolvedRoot, resolved) {
		http.NotFound(w, r)
		return
	}
	if !imageHeader(resolved, ext) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, resolved)
}

func imageExt(name string) (string, bool) {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		return ".png", true
	case ".jpg", ".jpeg":
		return ".jpg", true
	case ".webp":
		return ".webp", true
	default:
		return "", false
	}
}

func withinDir(root, full string) bool {
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == "." || rel == ".." {
		return false
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// withinResolved сравнивает уже раскрытые EvalSymlinks пути.
// Разделитель в конце не даёт принять соседний каталог с тем же началом имени.
func withinResolved(root, full string) bool {
	sep := string(filepath.Separator)
	if !strings.HasSuffix(root, sep) {
		root += sep
	}
	return strings.HasPrefix(full, root)
}

func imageHeader(path, ext string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 12)
	n, _ := io.ReadFull(f, buf)
	return files.LooksLikeImage(buf[:n], ext)
}
