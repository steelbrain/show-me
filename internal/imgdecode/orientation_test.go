package imgdecode

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func TestApplyOrientation(t *testing.T) {
	// Source rows: 1 2 3 / 4 5 6.
	src := image.NewGray(image.Rect(0, 0, 3, 2))
	copy(src.Pix, []uint8{1, 2, 3, 4, 5, 6})

	tests := []struct {
		orientation int
		width       int
		want        []uint8
	}{
		{orientation: 1, width: 3, want: []uint8{1, 2, 3, 4, 5, 6}},
		{orientation: 2, width: 3, want: []uint8{3, 2, 1, 6, 5, 4}},
		{orientation: 3, width: 3, want: []uint8{6, 5, 4, 3, 2, 1}},
		{orientation: 4, width: 3, want: []uint8{4, 5, 6, 1, 2, 3}},
		{orientation: 5, width: 2, want: []uint8{1, 4, 2, 5, 3, 6}},
		{orientation: 6, width: 2, want: []uint8{4, 1, 5, 2, 6, 3}},
		{orientation: 7, width: 2, want: []uint8{6, 3, 5, 2, 4, 1}},
		{orientation: 8, width: 2, want: []uint8{3, 6, 2, 5, 1, 4}},
	}

	for _, tt := range tests {
		got := applyOrientation(src, tt.orientation)
		if got.Bounds() != image.Rect(0, 0, tt.width, 6/tt.width) {
			t.Fatalf("orientation %d: bounds = %v, want width %d", tt.orientation, got.Bounds(), tt.width)
		}
		for i, want := range tt.want {
			pixel := color.GrayModel.Convert(got.At(i%tt.width, i/tt.width)).(color.Gray)
			if pixel.Y != want {
				t.Fatalf("orientation %d: pixel %d = %d, want %d", tt.orientation, i, pixel.Y, want)
			}
		}
	}
}

func TestDecodeToPNGAppliesJPEGOrientation(t *testing.T) {
	for _, order := range []binary.AppendByteOrder{binary.LittleEndian, binary.BigEndian} {
		input := jpegWithSegment(t, exifSegment(order, exifTypeShort, 6))

		result, err := DecodeToPNG(bytes.NewReader(input), Options{})
		if err != nil {
			t.Fatalf("DecodeToPNG returned error: %v", err)
		}
		assertPNGSize(t, result.PNG, 2, 4)
		if result.Width != 2 || result.Height != 4 {
			t.Fatalf("size = %dx%d, want 2x4", result.Width, result.Height)
		}
	}
}

func TestDecodeToPNGAppliesTIFFOrientation(t *testing.T) {
	// A 2x1 grayscale TIFF: header, directory, then the two pixels.
	order := binary.LittleEndian
	input := []byte("II*\x00\x08\x00\x00\x00")
	entries := [][2]uint16{{256, 2}, {257, 1}, {258, 8}, {259, 1}, {262, 1}, {273, 0}, {274, 6}, {277, 1}, {278, 1}, {279, 2}}
	pixels := 8 + 2 + len(entries)*12 + 4
	input = order.AppendUint16(input, uint16(len(entries)))
	for _, entry := range entries {
		if entry[0] == 273 {
			entry[1] = uint16(pixels)
		}
		input = order.AppendUint16(input, entry[0])
		input = order.AppendUint16(input, exifTypeShort)
		input = order.AppendUint32(input, 1)
		input = order.AppendUint32(input, uint32(entry[1]))
	}
	input = append(input, 0, 0, 0, 0, 255, 0)

	result, err := DecodeToPNG(bytes.NewReader(input), Options{})
	if err != nil {
		t.Fatalf("DecodeToPNG returned error: %v", err)
	}
	assertPNGSize(t, result.PNG, 1, 2)
	if got := decodeOutputPixel(t, result.PNG); got != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("top pixel = %#v, want white", got)
	}
}

func TestJPEGOrientationIgnoresMalformedData(t *testing.T) {
	valid := exifSegment(binary.LittleEndian, exifTypeShort, 6)
	farDirectory := bytes.Clone(valid)
	binary.LittleEndian.PutUint32(farDirectory[10:], 0xffffffff)

	tests := map[string][]byte{
		"no exif":          []byte("JFIF\x00"),
		"wrong type":       exifSegment(binary.LittleEndian, 4, 6),
		"zero value":       exifSegment(binary.LittleEndian, exifTypeShort, 0),
		"large value":      exifSegment(binary.LittleEndian, exifTypeShort, 9),
		"truncated entry":  valid[:len(valid)-6],
		"far directory":    farDirectory,
		"empty exif":       []byte("Exif\x00\x00"),
		"bad byte order":   []byte("Exif\x00\x00XX*\x00\x08\x00\x00\x00\x00\x00"),
		"missing segments": nil,
	}
	for name, segment := range tests {
		t.Run(name, func(t *testing.T) {
			if got := jpegOrientation(jpegWithSegment(t, segment)); got != orientationNormal {
				t.Fatalf("orientation = %d, want %d", got, orientationNormal)
			}
		})
	}

	input := jpegWithSegment(t, valid)
	if got := jpegOrientation(input); got != 6 {
		t.Fatalf("orientation = %d, want 6", got)
	}
	for size := range 34 { // Every cut before the end of the EXIF segment.
		if got := jpegOrientation(input[:size]); got != orientationNormal {
			t.Fatalf("orientation of %d bytes = %d, want %d", size, got, orientationNormal)
		}
	}
}

func jpegWithSegment(t *testing.T, segment []byte) []byte {
	t.Helper()

	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, image.NewGray(image.Rect(0, 0, 4, 2)), nil); err != nil {
		t.Fatalf("encode fixture: %v", err)
	}
	if segment == nil {
		return encoded.Bytes()
	}
	out := []byte{0xff, jpegMarkerSOI, 0xff, jpegMarkerAPP1}
	out = binary.BigEndian.AppendUint16(out, uint16(len(segment)+2))
	out = append(out, segment...)
	return append(out, encoded.Bytes()[2:]...)
}

func exifSegment(order binary.AppendByteOrder, valueType uint16, orientation uint16) []byte {
	out := []byte("Exif\x00\x00")
	if order.String() == binary.LittleEndian.String() {
		out = append(out, "II"...)
	} else {
		out = append(out, "MM"...)
	}
	out = order.AppendUint16(out, 42)
	out = order.AppendUint32(out, 8)
	out = order.AppendUint16(out, 1)
	out = order.AppendUint16(out, exifOrientationTag)
	out = order.AppendUint16(out, valueType)
	out = order.AppendUint32(out, 1)
	out = order.AppendUint16(out, orientation)
	return order.AppendUint16(out, 0)
}
