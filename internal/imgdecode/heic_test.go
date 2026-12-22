package imgdecode

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"strings"
	"testing"

	"github.com/gen2brain/h265/heic"
)

func TestDecodeToPNGFromHEIC(t *testing.T) {
	result, err := DecodeToPNG(bytes.NewReader(heicFixture(t, 0)), Options{})
	if err != nil {
		t.Fatalf("DecodeToPNG returned error: %v", err)
	}
	if result.Format != "heic" {
		t.Fatalf("format = %q, want heic", result.Format)
	}
	assertPNGSize(t, result.PNG, 40, 20)
	if got := decodeOutputPixel(t, result.PNG); got.R < 200 || got.B > 50 || got.A != 255 {
		t.Fatalf("top left pixel = %#v, want red", got)
	}
}

func TestDecodeToPNGTurnsHEICUpright(t *testing.T) {
	// One counterclockwise turn moves the blue right half to the top.
	result, err := DecodeToPNG(bytes.NewReader(heicFixture(t, 1)), Options{})
	if err != nil {
		t.Fatalf("DecodeToPNG returned error: %v", err)
	}
	assertPNGSize(t, result.PNG, 20, 40)
	if result.Width != 20 || result.Height != 40 {
		t.Fatalf("size = %dx%d, want 20x40", result.Width, result.Height)
	}
	if got := decodeOutputPixel(t, result.PNG); got.B < 200 || got.R > 50 {
		t.Fatalf("top left pixel = %#v, want blue", got)
	}
}

func TestDecodeToPNGLimitsHEICPixels(t *testing.T) {
	input := heicFixture(t, 0)
	if _, err := DecodeToPNG(bytes.NewReader(input), Options{MaxPixels: 40 * 20}); err != nil {
		t.Fatalf("image at the limit returned error: %v", err)
	}
	_, err := DecodeToPNG(bytes.NewReader(input), Options{MaxPixels: 40*20 - 1})
	if err == nil || !strings.Contains(err.Error(), "over limit") {
		t.Fatalf("expected pixel limit error, got %v", err)
	}
}

func TestDecodeToPNGRejectsTruncatedHEIC(t *testing.T) {
	input := heicFixture(t, 0)
	for _, size := range []int{12, 100, len(input) / 2, len(input) - 1} {
		if _, err := DecodeToPNG(bytes.NewReader(input[:size]), Options{}); err == nil {
			t.Fatalf("expected error for the first %d of %d bytes", size, len(input))
		}
	}
}

// heicFixture returns a 40x20 image, red on the left and blue on the right, with
// the given number of counterclockwise quarter turns.
func heicFixture(t *testing.T, turns byte) []byte {
	t.Helper()

	img := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	draw.Draw(img, image.Rect(0, 0, 20, 20), image.NewUniform(color.NRGBA{R: 255, A: 255}), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(20, 0, 40, 20), image.NewUniform(color.NRGBA{B: 255, A: 255}), image.Point{}, draw.Src)
	var out bytes.Buffer
	if err := heic.Encode(&out, img, heic.EncodeOptions{Quality: 90}); err != nil {
		t.Fatalf("encode fixture: %v", err)
	}
	data := out.Bytes()
	if turns > 0 {
		// The encoder cannot write a rotation, so turn the optional pixel
		// information property into one.
		at := bytes.Index(data, []byte("pixi"))
		if at < 0 {
			t.Fatal("fixture has no pixi property")
		}
		copy(data[at:], "irot")
		data[at+4] = turns
	}
	return data
}
