package controller

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"testing"
)

func productImageHeader(t *testing.T, filename string, content []byte) *multipart.FileHeader {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	reader := multipart.NewReader(&body, writer.Boundary())
	form, err := reader.ReadForm(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	return form.File["file"][0]
}

func TestValidateProductImageUploadRejectsSpoofedExtension(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.White)
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, img); err != nil {
		t.Fatal(err)
	}
	if err := validateProductImageUpload(productImageHeader(t, "dish.png", pngBytes.Bytes()), ".png"); err != nil {
		t.Fatalf("valid png rejected: %v", err)
	}
	if err := validateProductImageUpload(productImageHeader(t, "dish.jpg", pngBytes.Bytes()), ".jpg"); err == nil {
		t.Fatal("png bytes with jpg extension must be rejected")
	}
	if err := validateProductImageUpload(productImageHeader(t, "dish.png", []byte("<script>alert(1)</script>")), ".png"); err == nil {
		t.Fatal("script bytes with png extension must be rejected")
	}
}
