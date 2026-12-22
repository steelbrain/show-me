package imgdecode

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

func TestDecodeToPNGFromPNG(t *testing.T) {
	var input bytes.Buffer
	src := image.NewRGBA(image.Rect(0, 0, 2, 1))
	src.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	src.SetRGBA(1, 0, color.RGBA{G: 255, A: 255})
	if err := png.Encode(&input, src); err != nil {
		t.Fatalf("encode fixture: %v", err)
	}

	result, err := DecodeToPNG(&input, Options{})

	if err != nil {
		t.Fatalf("DecodeToPNG returned error: %v", err)
	}
	assertPNGSize(t, result.PNG, 2, 1)
	if result.Format != "png" {
		t.Fatalf("format = %q, want png", result.Format)
	}
	if result.Width != 2 || result.Height != 1 {
		t.Fatalf("size = %dx%d, want 2x1", result.Width, result.Height)
	}
}

func TestDecodeToPNGFromJPEG(t *testing.T) {
	var input bytes.Buffer
	src := image.NewRGBA(image.Rect(0, 0, 1, 1))
	src.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	if err := jpeg.Encode(&input, src, nil); err != nil {
		t.Fatalf("encode fixture: %v", err)
	}

	result, err := DecodeToPNG(&input, Options{})

	if err != nil {
		t.Fatalf("DecodeToPNG returned error: %v", err)
	}
	assertPNGSize(t, result.PNG, 1, 1)
	if result.Format != "jpeg" {
		t.Fatalf("format = %q, want jpeg", result.Format)
	}
}

func TestDecodeToPNGFromGIF(t *testing.T) {
	var input bytes.Buffer
	src := image.NewPaletted(image.Rect(0, 0, 1, 1), []color.Color{
		color.RGBA{A: 255},
		color.RGBA{R: 255, A: 255},
	})
	src.SetColorIndex(0, 0, 1)
	if err := gif.Encode(&input, src, nil); err != nil {
		t.Fatalf("encode fixture: %v", err)
	}

	result, err := DecodeToPNG(&input, Options{})

	if err != nil {
		t.Fatalf("DecodeToPNG returned error: %v", err)
	}
	assertPNGSize(t, result.PNG, 1, 1)
	if result.Format != "gif" {
		t.Fatalf("format = %q, want gif", result.Format)
	}
}

func TestDecodeToPNGPlacesPartialGIFFrameOnCanvas(t *testing.T) {
	frame := image.NewPaletted(image.Rect(2, 1, 4, 2), color.Palette{color.RGBA{R: 255, A: 255}})
	var input bytes.Buffer
	err := gif.EncodeAll(&input, &gif.GIF{
		Image:  []*image.Paletted{frame},
		Delay:  []int{0},
		Config: image.Config{Width: 10, Height: 5},
	})
	if err != nil {
		t.Fatalf("encode fixture: %v", err)
	}

	result, err := DecodeToPNG(&input, Options{})
	if err != nil {
		t.Fatalf("DecodeToPNG returned error: %v", err)
	}
	assertPNGSize(t, result.PNG, 10, 5)
	if result.Width != 10 || result.Height != 5 {
		t.Fatalf("size = %dx%d, want 10x5", result.Width, result.Height)
	}
	img, err := png.Decode(bytes.NewReader(result.PNG))
	if err != nil {
		t.Fatalf("decode output PNG: %v", err)
	}
	if got := color.NRGBAModel.Convert(img.At(2, 1)); got != (color.NRGBA{R: 255, A: 255}) {
		t.Fatalf("frame pixel = %#v, want red", got)
	}
	if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{}) {
		t.Fatalf("canvas pixel = %#v, want transparent", got)
	}
}

func TestDecodeToPNGAppliesPixelLimitToDecodedIconEntry(t *testing.T) {
	encode := func(size int) []byte {
		var out bytes.Buffer
		if err := png.Encode(&out, image.NewGray(image.Rect(0, 0, size, size))); err != nil {
			t.Fatalf("encode PNG fixture: %v", err)
		}
		return out.Bytes()
	}
	// The first entry passes the header check but has no pixels to decode.
	broken, large := encode(1)[:33], encode(20)

	var input bytes.Buffer
	writeFixtureLE(t, &input, []uint16{0, 1, 2})
	offset := uint32(6 + 2*16)
	for i, entry := range [][]byte{broken, large} {
		size := byte(32 >> i)
		input.Write([]byte{size, size, 0, 0})
		writeFixtureLE(t, &input, []uint16{1, 32})
		writeFixtureLE(t, &input, []uint32{uint32(len(entry)), offset})
		offset += uint32(len(entry))
	}
	input.Write(broken)
	input.Write(large)

	_, err := DecodeToPNG(&input, Options{MaxPixels: 100})
	if err == nil || !strings.Contains(err.Error(), "over limit") {
		t.Fatalf("expected pixel limit error, got %v", err)
	}
}

func TestDecodeToPNGFromWebP(t *testing.T) {
	tests := []struct {
		name   string
		data   string
		width  int
		height int
		want   color.NRGBA
	}{
		{name: "lossless", width: 2, height: 1, want: color.NRGBA{R: 255, A: 255},
			data: "UklGRhwAAABXRUJQVlA4TA8AAAAvAQAAAAcQ/Y/+ByKi/wEA"},
		{name: "lossy", width: 16, height: 16, want: color.NRGBA{B: 255, A: 255},
			data: "UklGRjoAAABXRUJQVlA4IC4AAACwAQCdASoQABAAAsBMJaACdAEO/gLsAP74Ryo/9tD//20P//bQ/6jvBskU5IAA"},
		{name: "lossy with alpha", width: 16, height: 16, want: color.NRGBA{B: 255, A: 128},
			data: "UklGRl4AAABXRUJQVlA4WAoAAAAQAAAADwAADwAAQUxQSAoAAAABB1DAiAhERP8DVlA4IC4AAACwAQCdASoQABAAAsBMJaACdAEO/gLsAP74Ryo/9tD//20P//bQ/6jvBskU5IAA"},
	}
	near := func(a uint8, b uint8) bool { return max(a, b)-min(a, b) <= 4 }

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input, err := base64.StdEncoding.DecodeString(tt.data)
			if err != nil {
				t.Fatalf("decode fixture: %v", err)
			}
			result, err := DecodeToPNG(bytes.NewReader(input), Options{})
			if err != nil {
				t.Fatalf("DecodeToPNG returned error: %v", err)
			}
			if result.Format != "webp" {
				t.Fatalf("format = %q, want webp", result.Format)
			}
			assertPNGSize(t, result.PNG, tt.width, tt.height)
			got := decodeOutputPixel(t, result.PNG)
			if !near(got.R, tt.want.R) || !near(got.G, tt.want.G) || !near(got.B, tt.want.B) || !near(got.A, tt.want.A) {
				t.Fatalf("pixel = %#v, want about %#v", got, tt.want)
			}
		})
	}
}

func TestDecodeToPNGExplainsAnimatedWebP(t *testing.T) {
	// An extended header with the animation flag for a 1x1 image, then an empty
	// animation chunk.
	input := []byte("RIFF\x1a\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00\x00ANIM\x00\x00\x00\x00")

	_, err := DecodeToPNG(bytes.NewReader(input), Options{})
	if err == nil || !strings.Contains(err.Error(), "animated WebP") {
		t.Fatalf("expected animated WebP error, got %v", err)
	}
}

func TestDecodeToPNGLimitsWorkOnRepeatedCorruptIconEntries(t *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewGray(image.Rect(0, 0, 10, 10))); err != nil {
		t.Fatalf("encode PNG fixture: %v", err)
	}
	broken := encoded.Bytes()[:33]

	const count = 5
	var input bytes.Buffer
	writeFixtureLE(t, &input, []uint16{0, 1, count})
	for range count {
		input.Write([]byte{10, 10, 0, 0})
		writeFixtureLE(t, &input, []uint16{1, 32})
		writeFixtureLE(t, &input, []uint32{uint32(len(broken)), 6 + count*16})
	}
	input.Write(broken)

	_, err := DecodeToPNG(&input, Options{MaxPixels: 250})
	if err == nil || !strings.Contains(err.Error(), "exceed the limit") {
		t.Fatalf("expected shared pixel limit error, got %v", err)
	}
}

func TestDecodeToPNGExplainsColorMappedTGA(t *testing.T) {
	input := tgaFixture()
	input[1], input[2] = 1, 1

	_, err := DecodeToPNG(bytes.NewReader(input), Options{})
	if err == nil || !strings.Contains(err.Error(), "color-mapped") {
		t.Fatalf("expected color-mapped TGA error, got %v", err)
	}
}

func TestDecodeToPNGFromBMP(t *testing.T) {
	var input bytes.Buffer
	src := image.NewRGBA(image.Rect(0, 0, 1, 1))
	src.SetRGBA(0, 0, color.RGBA{B: 255, A: 255})
	if err := bmp.Encode(&input, src); err != nil {
		t.Fatalf("encode fixture: %v", err)
	}

	result, err := DecodeToPNG(&input, Options{})

	if err != nil {
		t.Fatalf("DecodeToPNG returned error: %v", err)
	}
	assertPNGSize(t, result.PNG, 1, 1)
	if result.Format != "bmp" {
		t.Fatalf("format = %q, want bmp", result.Format)
	}
}

func TestDecodeToPNGFromTIFF(t *testing.T) {
	var input bytes.Buffer
	src := image.NewRGBA(image.Rect(0, 0, 1, 1))
	src.SetRGBA(0, 0, color.RGBA{G: 255, A: 255})
	if err := tiff.Encode(&input, src, nil); err != nil {
		t.Fatalf("encode fixture: %v", err)
	}

	result, err := DecodeToPNG(&input, Options{})

	if err != nil {
		t.Fatalf("DecodeToPNG returned error: %v", err)
	}
	assertPNGSize(t, result.PNG, 1, 1)
	if result.Format != "tiff" {
		t.Fatalf("format = %q, want tiff", result.Format)
	}
}

func TestDecodeToPNGFromPNM(t *testing.T) {
	input := strings.NewReader("P3\n1 1\n255\n0 255 0\n")

	result, err := DecodeToPNG(input, Options{})

	if err != nil {
		t.Fatalf("DecodeToPNG returned error: %v", err)
	}
	assertPNGSize(t, result.PNG, 1, 1)
	if result.Format != "pnm" {
		t.Fatalf("format = %q, want pnm", result.Format)
	}
}

func TestDecodeToPNGFromICO(t *testing.T) {
	input := iconFixture(t, 1)

	result, err := DecodeToPNG(bytes.NewReader(input), Options{})

	if err != nil {
		t.Fatalf("DecodeToPNG returned error: %v", err)
	}
	assertPNGSize(t, result.PNG, 1, 1)
	if result.Format != "ico" {
		t.Fatalf("format = %q, want ico", result.Format)
	}
}

func TestDecodeToPNGFromCUR(t *testing.T) {
	input := iconFixture(t, 2)

	result, err := DecodeToPNG(bytes.NewReader(input), Options{})

	if err != nil {
		t.Fatalf("DecodeToPNG returned error: %v", err)
	}
	assertPNGSize(t, result.PNG, 1, 1)
	if result.Format != "cur" {
		t.Fatalf("format = %q, want cur", result.Format)
	}
}

func TestDecodeToPNGFromTGA(t *testing.T) {
	input := tgaFixture()

	result, err := DecodeToPNG(bytes.NewReader(input), Options{})

	if err != nil {
		t.Fatalf("DecodeToPNG returned error: %v", err)
	}
	assertPNGSize(t, result.PNG, 1, 1)
	if result.Format != "tga" {
		t.Fatalf("format = %q, want tga", result.Format)
	}
	if got := decodeOutputPixel(t, result.PNG); got != (color.NRGBA{B: 255, A: 255}) {
		t.Fatalf("pixel = %#v, want blue", got)
	}
}

func TestDecodeToPNGPreservesTransparentBackgroundByDefault(t *testing.T) {
	var input bytes.Buffer
	src := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 128})
	if err := png.Encode(&input, src); err != nil {
		t.Fatalf("encode fixture: %v", err)
	}

	result, err := DecodeToPNG(&input, Options{})

	if err != nil {
		t.Fatalf("DecodeToPNG returned error: %v", err)
	}
	got := decodeOutputPixel(t, result.PNG)
	if got.A != 128 {
		t.Fatalf("alpha = %d, want 128", got.A)
	}
}

func TestDecodeToPNGFlattensTransparentImageOverBackground(t *testing.T) {
	var input bytes.Buffer
	src := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 128})
	if err := png.Encode(&input, src); err != nil {
		t.Fatalf("encode fixture: %v", err)
	}

	result, err := DecodeToPNG(&input, Options{
		Background: Background{
			Enabled: true,
			Color:   color.NRGBA{R: 255, G: 255, B: 255, A: 255},
		},
	})

	if err != nil {
		t.Fatalf("DecodeToPNG returned error: %v", err)
	}
	got := decodeOutputPixel(t, result.PNG)
	if got.A != 255 {
		t.Fatalf("alpha = %d, want 255", got.A)
	}
	if got.R != 255 || got.G < 126 || got.G > 127 || got.B < 126 || got.B > 127 {
		t.Fatalf("pixel = %#v, want red composited over white", got)
	}
}

func TestParseBackground(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    color.NRGBA
		enabled bool
	}{
		{name: "none", input: "none"},
		{name: "transparent", input: "transparent"},
		{name: "white", input: "white", enabled: true, want: color.NRGBA{R: 255, G: 255, B: 255, A: 255}},
		{name: "black", input: "black", enabled: true, want: color.NRGBA{A: 255}},
		{name: "short hex", input: "#0f8", enabled: true, want: color.NRGBA{G: 255, B: 136, A: 255}},
		{name: "long hex", input: "112233", enabled: true, want: color.NRGBA{R: 17, G: 34, B: 51, A: 255}},
		{name: "long hex alpha", input: "#11223344", enabled: true, want: color.NRGBA{R: 17, G: 34, B: 51, A: 68}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseBackground(tt.input)
			if err != nil {
				t.Fatalf("ParseBackground returned error: %v", err)
			}
			if got.Enabled != tt.enabled {
				t.Fatalf("enabled = %v, want %v", got.Enabled, tt.enabled)
			}
			if got.Color != tt.want {
				t.Fatalf("color = %#v, want %#v", got.Color, tt.want)
			}
		})
	}
}

func TestParseBackgroundRejectsInvalidValue(t *testing.T) {
	_, err := ParseBackground("not-a-color")

	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "invalid background") {
		t.Fatalf("expected invalid background error, got %v", err)
	}
}

func TestDecodeToPNGRejectsByteLimit(t *testing.T) {
	_, err := DecodeToPNG(strings.NewReader("12345"), Options{MaxBytes: 4})

	if err == nil {
		t.Fatal("expected byte limit error")
	}
	if !strings.Contains(err.Error(), "byte limit") {
		t.Fatalf("expected byte limit error, got %v", err)
	}
}

func TestDecodeToPNGRejectsPixelLimit(t *testing.T) {
	_, err := DecodeToPNG(strings.NewReader("P3\n2 2\n255\n0 0 0 0 0 0 0 0 0 0 0 0\n"), Options{MaxPixels: 3})

	if err == nil {
		t.Fatal("expected pixel limit error")
	}
	if !strings.Contains(err.Error(), "over limit") {
		t.Fatalf("expected pixel limit error, got %v", err)
	}
}

func TestSupportedFormats(t *testing.T) {
	formats := strings.Join(SupportedFormats(), ",")
	for _, want := range []string{"bmp", "cur", "gif", "heic", "heif", "ico", "jpeg", "jpg", "pbm", "pgm", "png", "pnm", "ppm", "tga", "tif", "tiff", "webp"} {
		if !strings.Contains(formats, want) {
			t.Fatalf("supported formats %q missing %q", formats, want)
		}
	}
}

func tgaFixture() []byte {
	var out bytes.Buffer
	out.WriteByte(0)
	out.WriteByte(0)
	out.WriteByte(2)
	out.Write(make([]byte, 5))
	writeFixtureLE(nil, &out, uint16(0))
	writeFixtureLE(nil, &out, uint16(0))
	writeFixtureLE(nil, &out, uint16(1))
	writeFixtureLE(nil, &out, uint16(1))
	out.WriteByte(24)
	out.WriteByte(1 << 5)
	out.Write([]byte{255, 0, 0})
	return out.Bytes()
}

func iconFixture(t *testing.T, kind uint16) []byte {
	t.Helper()

	var pngInput bytes.Buffer
	src := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	if err := png.Encode(&pngInput, src); err != nil {
		t.Fatalf("encode PNG fixture: %v", err)
	}

	var out bytes.Buffer
	writeFixtureLE(t, &out, uint16(0))
	writeFixtureLE(t, &out, kind)
	writeFixtureLE(t, &out, uint16(1))
	out.WriteByte(1)
	out.WriteByte(1)
	out.WriteByte(0)
	out.WriteByte(0)
	writeFixtureLE(t, &out, uint16(1))
	writeFixtureLE(t, &out, uint16(32))
	writeFixtureLE(t, &out, uint32(pngInput.Len()))
	writeFixtureLE(t, &out, uint32(22))
	out.Write(pngInput.Bytes())
	return out.Bytes()
}

func writeFixtureLE(t *testing.T, out *bytes.Buffer, value any) {
	if t != nil {
		t.Helper()
	}
	if err := binary.Write(out, binary.LittleEndian, value); err != nil {
		if t == nil {
			panic(err)
		}
		t.Fatalf("write fixture: %v", err)
	}
}

func assertPNGSize(t *testing.T, data []byte, width int, height int) {
	t.Helper()

	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode output PNG config: %v", err)
	}
	if cfg.Width != width || cfg.Height != height {
		t.Fatalf("PNG size = %dx%d, want %dx%d", cfg.Width, cfg.Height, width, height)
	}
}

func decodeOutputPixel(t *testing.T, data []byte) color.NRGBA {
	t.Helper()

	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode output PNG: %v", err)
	}
	return color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA)
}
