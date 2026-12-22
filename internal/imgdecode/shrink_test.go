package imgdecode

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestShrinkAveragesCoveredArea(t *testing.T) {
	tests := []struct {
		name   string
		width  int
		pixels []uint8
		dstW   int
		dstH   int
		want   []uint8
	}{
		{name: "whole blocks", width: 4, pixels: []uint8{0, 40, 100, 100, 40, 80, 100, 200}, dstW: 2, dstH: 1, want: []uint8{40, 125}},
		{name: "shared pixels", width: 3, pixels: []uint8{0, 90, 240}, dstW: 2, dstH: 1, want: []uint8{30, 190}},
		{name: "height only", width: 2, pixels: []uint8{0, 10, 90, 100, 240, 250}, dstW: 2, dstH: 2, want: []uint8{30, 40, 190, 200}},
		{name: "same size", width: 2, pixels: []uint8{1, 2, 3, 4}, dstW: 2, dstH: 2, want: []uint8{1, 2, 3, 4}},
		{name: "one pixel", width: 2, pixels: []uint8{0, 100, 100, 200}, dstW: 1, dstH: 1, want: []uint8{100}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Offset bounds make sure the source position is respected.
			src := image.NewGray(image.Rect(5, 7, 5+tt.width, 7+len(tt.pixels)/tt.width))
			copy(src.Pix, tt.pixels)

			got := shrink(src, tt.dstW, tt.dstH)
			if got.Bounds() != image.Rect(0, 0, tt.dstW, tt.dstH) {
				t.Fatalf("bounds = %v, want %dx%d", got.Bounds(), tt.dstW, tt.dstH)
			}
			for i, want := range tt.want {
				if pixel := got.At(i%tt.dstW, i/tt.dstW); pixel != (color.RGBA{want, want, want, 255}) {
					t.Fatalf("pixel %d = %v, want %d", i, pixel, want)
				}
			}
		})
	}
}

func TestShrinkIgnoresColorOfTransparentPixels(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{G: 255, A: 0})

	got := color.NRGBAModel.Convert(shrink(src, 1, 1).At(0, 0)).(color.NRGBA)
	if got.R != 255 || got.G != 0 || got.A != 128 {
		t.Fatalf("pixel = %#v, want half transparent red", got)
	}
}

func TestDecodeToPNGResizes(t *testing.T) {
	var input bytes.Buffer
	if err := png.Encode(&input, image.NewGray(image.Rect(0, 0, 40, 20))); err != nil {
		t.Fatalf("encode fixture: %v", err)
	}

	for _, tt := range []struct {
		name                  string
		askWidth, askHeight   int
		wantWidth, wantHeight int
	}{
		{name: "smaller", askWidth: 10, askHeight: 5, wantWidth: 10, wantHeight: 5},
		{name: "same", askWidth: 40, askHeight: 20, wantWidth: 40, wantHeight: 20},
		{name: "never enlarges", askWidth: 80, askHeight: 10, wantWidth: 40, wantHeight: 10},
		{name: "never empty", askWidth: 0, askHeight: -1, wantWidth: 1, wantHeight: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			result, err := DecodeToPNG(bytes.NewReader(input.Bytes()), Options{
				Resize: func(width int, height int) (int, int) {
					if width != 40 || height != 20 {
						t.Fatalf("Resize got %dx%d, want 40x20", width, height)
					}
					return tt.askWidth, tt.askHeight
				},
			})
			if err != nil {
				t.Fatalf("DecodeToPNG returned error: %v", err)
			}
			assertPNGSize(t, result.PNG, tt.wantWidth, tt.wantHeight)
			if result.Width != 40 || result.Height != 20 {
				t.Fatalf("reported size = %dx%d, want the original 40x20", result.Width, result.Height)
			}
		})
	}
}
