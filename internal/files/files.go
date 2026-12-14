package files

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

func Save(dir, filename string, content []byte) (string, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp":
	default:
		return "", errors.New("нужна картинка png, jpg или webp до 2 МБ")
	}
	if ext == ".jpeg" {
		ext = ".jpg"
	}
	if len(content) == 0 || len(content) > 2<<20 || !looksLikeImage(content, ext) {
		return "", errors.New("нужна картинка png, jpg или webp до 2 МБ")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := uuid.NewString() + ext
	if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
		return "", err
	}
	return name, nil
}

func looksLikeImage(b []byte, ext string) bool {
	if len(b) < 12 {
		return false
	}
	switch ext {
	case ".png":
		return string(b[:8]) == "\x89PNG\r\n\x1a\n"
	case ".jpg":
		return b[0] == 0xFF && b[1] == 0xD8
	case ".webp":
		return string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP"
	default:
		return false
	}
}
