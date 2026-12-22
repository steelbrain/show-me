package tga

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"testing"
)

func TestDecodeUncompressedTrueColorTGA(t *testing.T) {
	input := tgaHeader(1, 2, 24, imageTypeRGB, 0)
	input = append(input,
		255, 0, 0,
		0, 0, 255,
	)

	cfg, err := DecodeConfig(bytes.NewReader(input))
	if err != nil {
		t.Fatalf("DecodeConfig returned error: %v", err)
	}
	if cfg.Width != 1 || cfg.Height != 2 {
		t.Fatalf("config size = %dx%d, want 1x2", cfg.Width, cfg.Height)
	}

	img, err := Decode(bytes.NewReader(input))
	if err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{R: 255, A: 255}) {
		t.Fatalf("top pixel = %#v, want red", got)
	}
	if got := color.NRGBAModel.Convert(img.At(0, 1)); got != (color.NRGBA{B: 255, A: 255}) {
		t.Fatalf("bottom pixel = %#v, want blue", got)
	}
}

func TestDecodeConfigAcceptsHeaderWithoutRaster(t *testing.T) {
	input := tgaHeader(2, 3, 24, imageTypeRGB, originTop)

	cfg, err := DecodeConfig(bytes.NewReader(input))
	if err != nil {
		t.Fatalf("DecodeConfig returned error: %v", err)
	}
	if cfg.Width != 2 || cfg.Height != 3 {
		t.Fatalf("config size = %dx%d, want 2x3", cfg.Width, cfg.Height)
	}
}

func TestIsAcceptsSupportedHeaderWithoutRaster(t *testing.T) {
	input := tgaHeader(1, 1, 24, imageTypeRGB, originTop)

	if !Is(input) {
		t.Fatal("expected supported TGA header")
	}
}

func TestDecodeRLETrueColorTGA(t *testing.T) {
	input := tgaHeader(2, 1, 24, imageTypeRLERGB, originTop)
	input = append(input,
		0x81,
		0, 255, 0,
	)

	img, err := Decode(bytes.NewReader(input))
	if err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	for x := 0; x < 2; x++ {
		if got := color.NRGBAModel.Convert(img.At(x, 0)); got != (color.NRGBA{G: 255, A: 255}) {
			t.Fatalf("pixel %d = %#v, want green", x, got)
		}
	}
}

func TestDecodeGrayscaleTGA(t *testing.T) {
	input := tgaHeader(1, 1, 8, imageTypeGray, originTop)
	input = append(input, 128)

	img, err := Decode(bytes.NewReader(input))
	if err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{R: 128, G: 128, B: 128, A: 255}) {
		t.Fatalf("pixel = %#v, want gray", got)
	}
}

func TestDecode32BitTGAWithoutAlphaBitsIsOpaque(t *testing.T) {
	input := tgaHeader(1, 1, 32, imageTypeRGB, originTop)
	input = append(input, 0, 0, 255, 0)

	img, err := Decode(bytes.NewReader(input))
	if err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{R: 255, A: 255}) {
		t.Fatalf("pixel = %#v, want opaque red", got)
	}
}

func TestDecode32BitTGAWithAlphaBitsUsesAlpha(t *testing.T) {
	input := tgaHeader(1, 1, 32, imageTypeRGB, originTop|8)
	input = append(input, 0, 0, 255, 128)

	img, err := Decode(bytes.NewReader(input))
	if err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{R: 255, A: 128}) {
		t.Fatalf("pixel = %#v, want translucent red", got)
	}
}

func TestDecodeTGAWithRightOrigin(t *testing.T) {
	input := tgaHeader(2, 1, 24, imageTypeRGB, originTop|originRight)
	input = append(input,
		0, 0, 255,
		255, 0, 0,
	)

	img, err := Decode(bytes.NewReader(input))
	if err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{B: 255, A: 255}) {
		t.Fatalf("left pixel = %#v, want blue", got)
	}
	if got := color.NRGBAModel.Convert(img.At(1, 0)); got != (color.NRGBA{R: 255, A: 255}) {
		t.Fatalf("right pixel = %#v, want red", got)
	}
}

func TestDecodeRejectsInterleavedTGA(t *testing.T) {
	input := tgaHeader(1, 1, 24, imageTypeRGB, originTop|0x40)
	input = append(input, 0, 0, 255)

	_, err := Decode(bytes.NewReader(input))
	if err == nil {
		t.Fatal("expected interleaved TGA error")
	}
}

func TestDecodeRejectsColorMappedTGA(t *testing.T) {
	input := tgaHeader(1, 1, 8, 1, originTop)
	input[1] = 1

	_, err := Decode(bytes.NewReader(input))
	if err == nil {
		t.Fatal("expected color-mapped TGA error")
	}
}

func TestDecodeRejectsTruncatedTGA(t *testing.T) {
	input := tgaHeader(1, 1, 24, imageTypeRGB, originTop)
	input = append(input, 0)

	_, err := Decode(bytes.NewReader(input))
	if err == nil {
		t.Fatal("expected truncated TGA error")
	}
}

func tgaHeader(width uint16, height uint16, depth byte, imageType byte, descriptor byte) []byte {
	var out bytes.Buffer
	out.WriteByte(0)
	out.WriteByte(0)
	out.WriteByte(imageType)
	out.Write(make([]byte, 5))
	writeLE(&out, uint16(0))
	writeLE(&out, uint16(0))
	writeLE(&out, width)
	writeLE(&out, height)
	out.WriteByte(depth)
	out.WriteByte(descriptor)
	return out.Bytes()
}

func writeLE(out *bytes.Buffer, value any) {
	if err := binary.Write(out, binary.LittleEndian, value); err != nil {
		panic(err)
	}
}

func TestDecode16BitTGA(t *testing.T) {
	tests := []struct {
		name       string
		descriptor byte
		pixel      uint16
		want       color.NRGBA
	}{
		{name: "opaque red", descriptor: originTop, pixel: 0x7c00, want: color.NRGBA{R: 255, A: 255}},
		{name: "opaque green", descriptor: originTop | 1, pixel: 0x83e0, want: color.NRGBA{G: 255, A: 255}},
		{name: "transparent blue", descriptor: originTop | 1, pixel: 0x001f, want: color.NRGBA{B: 255}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := binary.LittleEndian.AppendUint16(tgaHeader(1, 1, 16, imageTypeRGB, tt.descriptor), tt.pixel)
			img, err := Decode(bytes.NewReader(input))
			if err != nil {
				t.Fatalf("Decode returned error: %v", err)
			}
			if got := img.At(0, 0); got != tt.want {
				t.Fatalf("pixel = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestDecodeRLERawPacketTGA(t *testing.T) {
	input := append(tgaHeader(2, 1, 24, imageTypeRLERGB, originTop), 0x01, 0, 0, 255, 255, 0, 0)

	img, err := Decode(bytes.NewReader(input))
	if err != nil {
		t.Fatalf("Decode returned error: %v", err)
	}
	if got := img.At(0, 0); got != (color.NRGBA{R: 255, A: 255}) {
		t.Fatalf("pixel 0 = %#v, want red", got)
	}
	if got := img.At(1, 0); got != (color.NRGBA{B: 255, A: 255}) {
		t.Fatalf("pixel 1 = %#v, want blue", got)
	}
}

func TestDecodeRejectsBadRLETGA(t *testing.T) {
	for name, packets := range map[string][]byte{
		"missing packet":  {},
		"truncated run":   {0x81, 0},
		"truncated raw":   {0x01, 0, 0, 255},
		"run past raster": {0x82, 0, 0, 255},
	} {
		t.Run(name, func(t *testing.T) {
			input := append(tgaHeader(2, 1, 24, imageTypeRLERGB, originTop), packets...)
			if _, err := Decode(bytes.NewReader(input)); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
