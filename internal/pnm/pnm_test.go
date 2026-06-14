package pnm

import (
	"bytes"
	"image/color"
	"strings"
	"testing"
)

func TestDecodeASCIIPPMWithComments(t *testing.T) {
	input := `P3
# dimensions
2 1
255
255 0 0
0 128 255
`

	img, err := Decode(strings.NewReader(input))

	if err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	if got := img.Bounds().Dx(); got != 2 {
		t.Fatalf("width = %d, want 2", got)
	}
	if got := color.RGBAModel.Convert(img.At(0, 0)); got != (color.RGBA{R: 255, A: 255}) {
		t.Fatalf("pixel 0 = %#v", got)
	}
	if got := color.RGBAModel.Convert(img.At(1, 0)); got != (color.RGBA{G: 128, B: 255, A: 255}) {
		t.Fatalf("pixel 1 = %#v", got)
	}
}

func TestDecodeRawPPM(t *testing.T) {
	input := append([]byte("P6\n2 1\n255\n"), []byte{255, 0, 0, 0, 128, 255}...)

	img, err := Decode(bytes.NewReader(input))

	if err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	if got := color.RGBAModel.Convert(img.At(0, 0)); got != (color.RGBA{R: 255, A: 255}) {
		t.Fatalf("pixel 0 = %#v", got)
	}
	if got := color.RGBAModel.Convert(img.At(1, 0)); got != (color.RGBA{G: 128, B: 255, A: 255}) {
		t.Fatalf("pixel 1 = %#v", got)
	}
}

func TestDecodeRawPPMWithCRLFHeader(t *testing.T) {
	input := append([]byte("P6\r\n1 1\r\n255\r\n"), []byte{255, 0, 0}...)

	img, err := Decode(bytes.NewReader(input))

	if err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	if got := color.RGBAModel.Convert(img.At(0, 0)); got != (color.RGBA{R: 255, A: 255}) {
		t.Fatalf("pixel = %#v", got)
	}
}

func TestDecodeRawBitmap(t *testing.T) {
	input := append([]byte("P4\n8 1\n"), byte(0b1000_0001))

	img, err := Decode(bytes.NewReader(input))

	if err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	if got := color.GrayModel.Convert(img.At(0, 0)); got != (color.Gray{Y: 0}) {
		t.Fatalf("pixel 0 = %#v", got)
	}
	if got := color.GrayModel.Convert(img.At(1, 0)); got != (color.Gray{Y: 255}) {
		t.Fatalf("pixel 1 = %#v", got)
	}
	if got := color.GrayModel.Convert(img.At(7, 0)); got != (color.Gray{Y: 0}) {
		t.Fatalf("pixel 7 = %#v", got)
	}
}

func TestDecodeRawPGM16Bit(t *testing.T) {
	input := append([]byte("P5\n2 1\n65535\n"), []byte{0xff, 0xff, 0x80, 0x00}...)

	img, err := Decode(bytes.NewReader(input))

	if err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	if got := color.GrayModel.Convert(img.At(0, 0)); got != (color.Gray{Y: 255}) {
		t.Fatalf("pixel 0 = %#v", got)
	}
	if got := color.GrayModel.Convert(img.At(1, 0)); got != (color.Gray{Y: 128}) {
		t.Fatalf("pixel 1 = %#v", got)
	}
}

func TestDecodeConfig(t *testing.T) {
	cfg, err := DecodeConfig(strings.NewReader("P2\n3 4\n15\n"))

	if err != nil {
		t.Fatalf("DecodeConfig returned error: %v", err)
	}
	if cfg.Width != 3 || cfg.Height != 4 {
		t.Fatalf("config size = %dx%d, want 3x4", cfg.Width, cfg.Height)
	}
}

func TestDecodeRejectsBadMagic(t *testing.T) {
	_, err := Decode(strings.NewReader("P9\n1 1\n"))

	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "magic") {
		t.Fatalf("expected magic error, got %v", err)
	}
}

func TestDecodeRejectsTruncatedRawRaster(t *testing.T) {
	_, err := Decode(bytes.NewReader([]byte("P6\n2 1\n255\n\xff")))

	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "truncated") {
		t.Fatalf("expected truncated error, got %v", err)
	}
}
