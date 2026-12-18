package api

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

func TestImageValidationAndStorage(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	if !validImage(bytes.NewReader(b.Bytes()), "image/png") || validImage(bytes.NewReader(b.Bytes()), "image/jpeg") || validImage(bytes.NewReader(b.Bytes()[:34]), "image/png") {
		t.Fatal("invalid MIME or truncated image accepted, or valid PNG rejected")
	}
	b.Reset()
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 8193, 1))); err != nil {
		t.Fatal(err)
	}
	if validImage(bytes.NewReader(b.Bytes()), "image/png") {
		t.Fatal("oversized image accepted")
	}
	dir := t.TempDir()
	var storage uploadStorage
	if storage.reserve(dir, 10, 10) != nil || storage.reserve(dir, 1, 10) == nil {
		t.Fatal("bad quota accounting")
	}
}
