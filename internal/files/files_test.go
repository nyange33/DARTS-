package files

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func TestPrepareShrinksLargePhoto(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 2400, 1200))
	for y := 0; y < 1200; y++ {
		for x := 0; x < 2400; x++ {
			src.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 80, A: 255})
		}
	}
	var raw bytes.Buffer
	if err := jpeg.Encode(&raw, src, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	out, ext, err := Prepare("phone.jpg", raw.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if ext != ".jpg" {
		t.Fatal(ext)
	}
	img, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	if b.Dx() > MaxSide || b.Dy() > MaxSide {
		t.Fatalf("still large: %dx%d", b.Dx(), b.Dy())
	}
	if len(out) > MaxSavedBytes {
		t.Fatal(len(out))
	}
}

func TestPrepareRejectsHugeInput(t *testing.T) {
	raw := make([]byte, MaxInputBytes+1)
	raw[0], raw[1] = 0xFF, 0xD8
	if _, _, err := Prepare("big.jpg", raw); err == nil {
		t.Fatal("expected error")
	}
}

func TestSaveWritesResizedFile(t *testing.T) {
	dir := t.TempDir()
	src := image.NewRGBA(image.Rect(0, 0, 32, 32))
	var raw bytes.Buffer
	if err := jpeg.Encode(&raw, src, nil); err != nil {
		t.Fatal(err)
	}
	name, err := Save(dir, "logo.jpg", raw.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
}
