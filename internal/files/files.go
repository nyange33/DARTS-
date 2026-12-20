package files

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	_ "golang.org/x/image/webp"
)

const (
	MaxInputBytes = 20 << 20
	MaxSide       = 1600
	MaxSavedBytes = 2 << 20
)

var errBadImage = errors.New("нужна картинка png, jpg или webp до 20 МБ")
var errTooBig = errors.New("картинка слишком большая даже после сжатия, выберите файл поменьше")

func Save(dir, filename string, content []byte) (string, error) {
	prepared, ext, err := Prepare(filename, content)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := uuid.NewString() + ext
	if err := os.WriteFile(filepath.Join(dir, name), prepared, 0o644); err != nil {
		return "", err
	}
	return name, nil
}

// Prepare принимает крупное фото, уменьшает его и возвращает байты для диска.
func Prepare(filename string, content []byte) ([]byte, string, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == ".jpeg" {
		ext = ".jpg"
	}
	switch ext {
	case ".png", ".jpg", ".webp":
	default:
		return nil, "", errBadImage
	}
	if len(content) == 0 || len(content) > MaxInputBytes || !LooksLikeImage(content, ext) {
		return nil, "", errBadImage
	}
	img, _, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return nil, "", errors.New("не удалось прочитать картинку")
	}
	img = fit(img, MaxSide)
	var buf bytes.Buffer
	outExt := ext
	if ext == ".png" {
		if err := png.Encode(&buf, img); err != nil {
			return nil, "", errors.New("не удалось сохранить картинку")
		}
		if buf.Len() > MaxSavedBytes {
			buf.Reset()
			if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 82}); err != nil {
				return nil, "", errors.New("не удалось сохранить картинку")
			}
			outExt = ".jpg"
		}
	} else {
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
			return nil, "", errors.New("не удалось сохранить картинку")
		}
		outExt = ".jpg"
	}
	if buf.Len() == 0 || buf.Len() > MaxSavedBytes {
		return nil, "", errTooBig
	}
	return buf.Bytes(), outExt, nil
}

func fit(src image.Image, maxSide int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxSide && h <= maxSide {
		return src
	}
	scale := float64(maxSide) / float64(w)
	if h > w {
		scale = float64(maxSide) / float64(h)
	}
	nw := int(float64(w) * scale)
	nh := int(float64(h) * scale)
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		sy := b.Min.Y + y*h/nh
		for x := 0; x < nw; x++ {
			sx := b.Min.X + x*w/nw
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst
}

func LooksLikeImage(b []byte, ext string) bool {
	if len(b) < 12 {
		return false
	}
	switch ext {
	case ".png":
		return string(b[:8]) == "\x89PNG\r\n\x1a\n"
	case ".jpg", ".jpeg":
		return b[0] == 0xFF && b[1] == 0xD8
	case ".webp":
		return string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP"
	default:
		return false
	}
}
