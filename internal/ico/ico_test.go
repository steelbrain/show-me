package ico

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestDecodePNGIcon(t *testing.T) {
	input := iconFile(t, iconType, pngFixture(t, 2, 1))

	cfg, kind, err := DecodeConfig(bytes.NewReader(input))
	if err != nil {
		t.Fatalf("DecodeConfig returned error: %v", err)
	}
	if kind != "ico" {
		t.Fatalf("kind = %q, want ico", kind)
	}
	if cfg.Width != 2 || cfg.Height != 1 {
		t.Fatalf("config size = %dx%d, want 2x1", cfg.Width, cfg.Height)
	}

	img, kind, err := Decode(bytes.NewReader(input))
	if err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	if kind != "ico" {
		t.Fatalf("kind = %q, want ico", kind)
	}
	if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{R: 255, A: 255}) {
		t.Fatalf("pixel = %#v, want red", got)
	}
}

func TestDecodePNGCursor(t *testing.T) {
	input := iconFile(t, cursorType, pngFixture(t, 1, 1))

	cfg, kind, err := DecodeConfig(bytes.NewReader(input))
	if err != nil {
		t.Fatalf("DecodeConfig returned error: %v", err)
	}
	if kind != "cur" {
		t.Fatalf("kind = %q, want cur", kind)
	}
	if cfg.Width != 1 || cfg.Height != 1 {
		t.Fatalf("config size = %dx%d, want 1x1", cfg.Width, cfg.Height)
	}
}

func TestDecodeChoosesLargestSupportedEntry(t *testing.T) {
	input := iconFile(t, iconType, pngFixture(t, 1, 1), pngFixture(t, 2, 2))

	cfg, _, err := DecodeConfig(bytes.NewReader(input))
	if err != nil {
		t.Fatalf("DecodeConfig returned error: %v", err)
	}
	if cfg.Width != 2 || cfg.Height != 2 {
		t.Fatalf("config size = %dx%d, want 2x2", cfg.Width, cfg.Height)
	}
}

func TestDecodeDIB32IconWithMask(t *testing.T) {
	input := iconFile(t, iconType, dib32Fixture())

	img, _, err := Decode(bytes.NewReader(input))
	if err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}

	if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{R: 255, A: 255}) {
		t.Fatalf("pixel 0 = %#v, want opaque red", got)
	}
	if got := color.NRGBAModel.Convert(img.At(1, 0)); got != (color.NRGBA{G: 255, A: 0}) {
		t.Fatalf("pixel 1 = %#v, want transparent green", got)
	}
}

func TestDecodeDIB24Icon(t *testing.T) {
	input := iconFile(t, iconType, dib24Fixture())

	img, _, err := Decode(bytes.NewReader(input))
	if err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{B: 255, A: 255}) {
		t.Fatalf("pixel = %#v, want opaque blue", got)
	}
}

func TestDecodeRejectsBadDirectory(t *testing.T) {
	_, _, err := Decode(bytes.NewReader([]byte("nope")))

	if err == nil {
		t.Fatal("expected error")
	}
}

func iconFile(t *testing.T, kind uint16, entries ...[]byte) []byte {
	t.Helper()

	headerLen := fileHeaderSize + len(entries)*dirEntrySize
	var out bytes.Buffer
	writeLE(t, &out, uint16(0))
	writeLE(t, &out, kind)
	writeLE(t, &out, uint16(len(entries)))

	offset := headerLen
	for _, entry := range entries {
		width, height := entrySize(t, entry)
		out.WriteByte(iconDirDimension(width))
		out.WriteByte(iconDirDimension(height))
		out.WriteByte(0)
		out.WriteByte(0)
		writeLE(t, &out, uint16(1))
		writeLE(t, &out, uint16(32))
		writeLE(t, &out, uint32(len(entry)))
		writeLE(t, &out, uint32(offset))
		offset += len(entry)
	}
	for _, entry := range entries {
		out.Write(entry)
	}
	return out.Bytes()
}

func entrySize(t *testing.T, entry []byte) (int, int) {
	t.Helper()

	if isPNG(entry) {
		cfg, err := png.DecodeConfig(bytes.NewReader(entry))
		if err != nil {
			t.Fatalf("decode fixture PNG config: %v", err)
		}
		return cfg.Width, cfg.Height
	}
	cfg, _, err := parseDIBConfig(entry)
	if err != nil {
		t.Fatalf("parse fixture DIB config: %v", err)
	}
	return cfg.Width, cfg.Height
}

func iconDirDimension(value int) byte {
	if value == 256 {
		return 0
	}
	return byte(value)
}

func pngFixture(t *testing.T, width int, height int) []byte {
	t.Helper()

	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatalf("encode PNG fixture: %v", err)
	}
	return out.Bytes()
}

func dib32Fixture() []byte {
	var out bytes.Buffer
	writeDIBHeader(&out, 2, 2, 32, 12)
	out.Write([]byte{
		0, 0, 255, 255,
		0, 255, 0, 255,
	})
	out.Write([]byte{0b0100_0000, 0, 0, 0})
	return out.Bytes()
}

func dib24Fixture() []byte {
	var out bytes.Buffer
	writeDIBHeader(&out, 1, 2, 24, 8)
	out.Write([]byte{255, 0, 0, 0})
	out.Write([]byte{0, 0, 0, 0})
	return out.Bytes()
}

func writeDIBHeader(out *bytes.Buffer, width int32, storedHeight int32, bpp uint16, imageSize uint32) {
	writeLE(nil, out, uint32(bitmapInfoSize))
	writeLE(nil, out, width)
	writeLE(nil, out, storedHeight)
	writeLE(nil, out, uint16(1))
	writeLE(nil, out, bpp)
	writeLE(nil, out, uint32(0))
	writeLE(nil, out, imageSize)
	writeLE(nil, out, int32(0))
	writeLE(nil, out, int32(0))
	writeLE(nil, out, uint32(0))
	writeLE(nil, out, uint32(0))
}

func writeLE(t *testing.T, out *bytes.Buffer, value any) {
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
