package ico

import (
	"bytes"
	"encoding/binary"
	"errors"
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

	img, kind, err := Decode(bytes.NewReader(input), nil)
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
	input := iconFile(t, iconType, dib32Fixture(0, 0))

	img, _, err := Decode(bytes.NewReader(input), nil)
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

func TestDecodeDIB32IconWithAlphaIgnoresMask(t *testing.T) {
	input := iconFile(t, iconType, dib32Fixture(255, 128))

	img, _, err := Decode(bytes.NewReader(input), nil)
	if err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	if got := color.NRGBAModel.Convert(img.At(1, 0)); got != (color.NRGBA{G: 255, A: 128}) {
		t.Fatalf("pixel 1 = %#v, want translucent green", got)
	}
}

func TestDecodeChecksTheEntryItDecodes(t *testing.T) {
	// The first entry has a valid header but no pixels, so Decode falls through
	// to the second one.
	broken := pngFixture(t, 1, 1)[:33]
	input := iconFile(t, iconType, broken, pngFixture(t, 3, 3))
	input[6], input[7] = 200, 200

	errTooLarge := errors.New("too large")
	_, _, err := Decode(bytes.NewReader(input), func(cfg image.Config) error {
		if cfg.Width > 2 {
			return errTooLarge
		}
		return nil
	})
	if !errors.Is(err, errTooLarge) {
		t.Fatalf("error = %v, want %v", err, errTooLarge)
	}
}

func TestDecodeCursorIgnoresHotspotWhenChoosingEntry(t *testing.T) {
	input := iconFile(t, cursorType, dib24Fixture(), pngFixture(t, 1, 1))
	// The directory holds the hotspot row here for cursors, not the bit depth.
	binary.LittleEndian.PutUint16(input[fileHeaderSize+6:], 64)
	binary.LittleEndian.PutUint16(input[fileHeaderSize+dirEntrySize+6:], 0)

	img, _, err := Decode(bytes.NewReader(input), nil)
	if err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{R: 255, A: 255}) {
		t.Fatalf("pixel = %#v, want red from the 32-bit entry", got)
	}
}

func TestDecodeDIB24Icon(t *testing.T) {
	input := iconFile(t, iconType, dib24Fixture())

	img, _, err := Decode(bytes.NewReader(input), nil)
	if err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{B: 255, A: 255}) {
		t.Fatalf("pixel = %#v, want opaque blue", got)
	}
}

func TestDecodeRejectsBadDirectory(t *testing.T) {
	_, _, err := Decode(bytes.NewReader([]byte("nope")), nil)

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

func dib32Fixture(alpha0 byte, alpha1 byte) []byte {
	var out bytes.Buffer
	writeDIBHeader(&out, 2, 2, 32, 12)
	out.Write([]byte{
		0, 0, 255, alpha0,
		0, 255, 0, alpha1,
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

func TestDecodePaletteIcon(t *testing.T) {
	// One 3x1 row of palette indexes 1, 0, 1 with the last pixel masked out.
	for bpp, pixels := range map[uint16][]byte{
		1: {0b1010_0000, 0, 0, 0},
		4: {0x10, 0x10, 0, 0},
		8: {1, 0, 1, 0},
	} {
		var entry bytes.Buffer
		writeDIBHeader(&entry, 3, 2, bpp, 8)
		binary.LittleEndian.PutUint32(entry.Bytes()[32:], 2)
		entry.Write([]byte{255, 0, 0, 0, 0, 0, 255, 0}) // Blue, red.
		entry.Write(pixels)
		entry.Write([]byte{0b0010_0000, 0, 0, 0})

		img, _, err := Decode(bytes.NewReader(iconFile(t, iconType, entry.Bytes())), nil)
		if err != nil {
			t.Fatalf("%d bpp: Decode returned error: %v", bpp, err)
		}
		for x, want := range []color.NRGBA{{R: 255, A: 255}, {B: 255, A: 255}, {R: 255}} {
			if got := img.At(x, 0); got != want {
				t.Fatalf("%d bpp: pixel %d = %#v, want %#v", bpp, x, got, want)
			}
		}
	}
}
