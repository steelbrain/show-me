// Package ico decodes Windows icon and cursor files.
package ico

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"sort"
)

const (
	fileHeaderSize  = 6
	dirEntrySize    = 16
	iconType        = 1
	cursorType      = 2
	bitmapInfoSize  = 40
	pngHeader       = "\x89PNG\r\n\x1a\n"
	maxDirectoryLen = 4096
)

// DecodeConfig reads an ICO or CUR image header.
func DecodeConfig(r io.Reader) (image.Config, string, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return image.Config{}, "", err
	}

	kind, entries, err := parseDirectory(data)
	if err != nil {
		return image.Config{}, "", err
	}

	for _, entry := range entries {
		cfg, err := decodeEntryConfig(entry.data)
		if err == nil {
			return cfg, kind, nil
		}
	}
	return image.Config{}, "", errors.New("ico: no supported image entry")
}

// Decode reads an ICO or CUR image. When check is not nil, it is called with the
// dimensions of each entry before that entry is decoded, and an error from it
// stops decoding. The entry decoded here can differ from the one DecodeConfig
// reports, because an entry with a valid header can still have corrupt pixels.
func Decode(r io.Reader, check func(image.Config) error) (image.Image, string, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, "", err
	}

	kind, entries, err := parseDirectory(data)
	if err != nil {
		return nil, "", err
	}

	for _, entry := range entries {
		cfg, err := decodeEntryConfig(entry.data)
		if err != nil {
			continue
		}
		if check != nil {
			if err := check(cfg); err != nil {
				return nil, "", err
			}
		}
		img, err := decodeEntry(entry.data)
		if err == nil {
			return img, kind, nil
		}
	}
	return nil, "", errors.New("ico: no supported image entry")
}

// Is reports whether data starts with an ICO or CUR directory header.
func Is(data []byte) bool {
	if len(data) < fileHeaderSize {
		return false
	}
	reserved := binary.LittleEndian.Uint16(data[0:2])
	kind := binary.LittleEndian.Uint16(data[2:4])
	count := binary.LittleEndian.Uint16(data[4:6])
	return reserved == 0 && (kind == iconType || kind == cursorType) && count > 0
}

type directoryEntry struct {
	width  int
	height int
	bpp    int
	size   uint32
	index  int
	data   []byte
}

func parseDirectory(data []byte) (string, []directoryEntry, error) {
	if !Is(data) {
		return "", nil, errors.New("ico: invalid icon directory")
	}

	kindValue := binary.LittleEndian.Uint16(data[2:4])
	kind := "ico"
	if kindValue == cursorType {
		kind = "cur"
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	if count > maxDirectoryLen || count > (len(data)-fileHeaderSize)/dirEntrySize {
		return "", nil, errors.New("ico: truncated icon directory")
	}

	entries := make([]directoryEntry, 0, count)
	for index := 0; index < count; index++ {
		from := fileHeaderSize + index*dirEntrySize
		raw := data[from : from+dirEntrySize]
		size := binary.LittleEndian.Uint32(raw[8:12])
		offset := binary.LittleEndian.Uint32(raw[12:16])
		if size == 0 || offset > uint32(len(data)) || size > uint32(len(data))-offset {
			continue
		}

		entry := directoryEntry{
			width:  iconDimension(raw[0]),
			height: iconDimension(raw[1]),
			bpp:    int(binary.LittleEndian.Uint16(raw[6:8])),
			size:   size,
			index:  index,
			data:   data[offset : offset+size],
		}
		if kindValue == cursorType {
			// Cursor directories store the hotspot where icons store the depth.
			entry.bpp = payloadDepth(entry.data)
		}
		entries = append(entries, entry)
	}
	if len(entries) == 0 {
		return "", nil, errors.New("ico: no valid image entries")
	}

	sort.SliceStable(entries, func(i int, j int) bool {
		left := entries[i]
		right := entries[j]
		if left.width*left.height != right.width*right.height {
			return left.width*left.height > right.width*right.height
		}
		if left.bpp != right.bpp {
			return left.bpp > right.bpp
		}
		if left.size != right.size {
			return left.size > right.size
		}
		return left.index < right.index
	})

	return kind, entries, nil
}

func iconDimension(value byte) int {
	if value == 0 {
		return 256
	}
	return int(value)
}

func payloadDepth(data []byte) int {
	if isPNG(data) {
		return 32
	}
	if len(data) < bitmapInfoSize {
		return 0
	}
	return int(binary.LittleEndian.Uint16(data[14:16]))
}

func decodeEntryConfig(data []byte) (image.Config, error) {
	if isPNG(data) {
		return png.DecodeConfig(bytes.NewReader(data))
	}
	cfg, _, err := parseDIBConfig(data)
	return cfg, err
}

func decodeEntry(data []byte) (image.Image, error) {
	if isPNG(data) {
		return png.Decode(bytes.NewReader(data))
	}
	return decodeDIB(data)
}

func isPNG(data []byte) bool {
	return len(data) >= len(pngHeader) && string(data[:len(pngHeader)]) == pngHeader
}

type dibConfig struct {
	width          int
	height         int
	bpp            int
	topDown        bool
	headerSize     int
	paletteEntries int
	pixelOffset    int
	pixelStride    int
	maskOffset     int
	maskStride     int
	hasMask        bool
}

func parseDIBConfig(data []byte) (image.Config, dibConfig, error) {
	if len(data) < bitmapInfoSize {
		return image.Config{}, dibConfig{}, io.ErrUnexpectedEOF
	}

	headerSize := int(binary.LittleEndian.Uint32(data[0:4]))
	if headerSize < bitmapInfoSize || headerSize > len(data) {
		return image.Config{}, dibConfig{}, errors.New("ico: unsupported DIB header")
	}

	width := int(int32(binary.LittleEndian.Uint32(data[4:8])))
	rawHeight := int(int32(binary.LittleEndian.Uint32(data[8:12])))
	if width <= 0 || rawHeight == 0 {
		return image.Config{}, dibConfig{}, errors.New("ico: invalid DIB dimensions")
	}

	topDown := rawHeight < 0
	if topDown {
		rawHeight = -rawHeight
	}
	if rawHeight%2 != 0 {
		return image.Config{}, dibConfig{}, errors.New("ico: invalid DIB mask height")
	}
	height := rawHeight / 2
	if height <= 0 {
		return image.Config{}, dibConfig{}, errors.New("ico: invalid DIB height")
	}

	planes := binary.LittleEndian.Uint16(data[12:14])
	bpp := int(binary.LittleEndian.Uint16(data[14:16]))
	compression := binary.LittleEndian.Uint32(data[16:20])
	if planes != 1 || compression != 0 {
		return image.Config{}, dibConfig{}, errors.New("ico: unsupported compressed DIB")
	}
	if bpp != 1 && bpp != 2 && bpp != 4 && bpp != 8 && bpp != 24 && bpp != 32 {
		return image.Config{}, dibConfig{}, errors.New("ico: unsupported DIB bit depth")
	}

	paletteEntries := 0
	if bpp <= 8 {
		paletteEntries = int(binary.LittleEndian.Uint32(data[32:36]))
		if paletteEntries == 0 {
			paletteEntries = 1 << bpp
		}
	}

	paletteBytes, err := checkedMul(paletteEntries, 4)
	if err != nil {
		return image.Config{}, dibConfig{}, err
	}
	pixelOffset := headerSize + paletteBytes
	if pixelOffset < headerSize {
		return image.Config{}, dibConfig{}, errors.New("ico: size overflow")
	}

	pixelStride, err := alignedStride(width, bpp)
	if err != nil {
		return image.Config{}, dibConfig{}, err
	}
	maskStride, err := alignedStride(width, 1)
	if err != nil {
		return image.Config{}, dibConfig{}, err
	}
	pixelBytes, err := checkedMul(pixelStride, height)
	if err != nil {
		return image.Config{}, dibConfig{}, err
	}
	maskBytes, err := checkedMul(maskStride, height)
	if err != nil {
		return image.Config{}, dibConfig{}, err
	}
	maskOffset := pixelOffset + pixelBytes
	if pixelOffset < headerSize || pixelOffset > len(data) || pixelBytes > len(data)-pixelOffset {
		return image.Config{}, dibConfig{}, io.ErrUnexpectedEOF
	}

	hasMask := maskOffset <= len(data) && maskBytes <= len(data)-maskOffset
	cfg := dibConfig{
		width:          width,
		height:         height,
		bpp:            bpp,
		topDown:        topDown,
		headerSize:     headerSize,
		paletteEntries: paletteEntries,
		pixelOffset:    pixelOffset,
		pixelStride:    pixelStride,
		maskOffset:     maskOffset,
		maskStride:     maskStride,
		hasMask:        hasMask,
	}
	return image.Config{ColorModel: color.NRGBAModel, Width: width, Height: height}, cfg, nil
}

func decodeDIB(data []byte) (image.Image, error) {
	_, cfg, err := parseDIBConfig(data)
	if err != nil {
		return nil, err
	}

	palette, err := readPalette(data, cfg)
	if err != nil {
		return nil, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, cfg.width, cfg.height))
	hasAlpha := false
	for y := 0; y < cfg.height; y++ {
		sourceY := sourceRow(y, cfg.height, cfg.topDown)
		row := data[cfg.pixelOffset+sourceY*cfg.pixelStride : cfg.pixelOffset+(sourceY+1)*cfg.pixelStride]
		for x := 0; x < cfg.width; x++ {
			c, alpha, err := decodeDIBPixel(row, x, cfg.bpp, palette)
			if err != nil {
				return nil, err
			}
			if alpha {
				hasAlpha = true
			}
			img.SetNRGBA(x, y, c)
		}
	}

	// A 32-bit image with an alpha channel ignores the 1-bit mask, which would
	// otherwise cut off its partly transparent edges.
	if cfg.bpp == 32 && hasAlpha {
		return img, nil
	}
	if cfg.bpp == 32 {
		fillAlpha(img, 0xff)
	}
	if cfg.hasMask {
		applyMask(img, data, cfg)
	}

	return img, nil
}

func readPalette(data []byte, cfg dibConfig) ([]color.NRGBA, error) {
	if cfg.paletteEntries == 0 {
		return nil, nil
	}
	paletteBytes := cfg.paletteEntries * 4
	from := cfg.headerSize
	if from > len(data) || paletteBytes > len(data)-from {
		return nil, io.ErrUnexpectedEOF
	}
	palette := make([]color.NRGBA, cfg.paletteEntries)
	for i := range palette {
		entry := data[from+i*4 : from+(i+1)*4]
		palette[i] = color.NRGBA{R: entry[2], G: entry[1], B: entry[0], A: 0xff}
	}
	return palette, nil
}

func decodeDIBPixel(row []byte, x int, bpp int, palette []color.NRGBA) (color.NRGBA, bool, error) {
	switch bpp {
	case 32:
		offset := x * 4
		c := color.NRGBA{R: row[offset+2], G: row[offset+1], B: row[offset], A: row[offset+3]}
		return c, c.A != 0, nil
	case 24:
		offset := x * 3
		return color.NRGBA{R: row[offset+2], G: row[offset+1], B: row[offset], A: 0xff}, false, nil
	default:
		index := packedPaletteIndex(row, x, bpp)
		if int(index) >= len(palette) {
			return color.NRGBA{}, false, errors.New("ico: invalid palette index")
		}
		return palette[index], false, nil
	}
}

func packedPaletteIndex(row []byte, x int, bpp int) uint8 {
	bitOffset := x * bpp
	byteIndex := bitOffset / 8
	shift := 8 - bpp - bitOffset%8
	return (row[byteIndex] >> shift) & uint8((1<<bpp)-1)
}

func applyMask(img *image.NRGBA, data []byte, cfg dibConfig) {
	for y := 0; y < cfg.height; y++ {
		sourceY := sourceRow(y, cfg.height, cfg.topDown)
		row := data[cfg.maskOffset+sourceY*cfg.maskStride : cfg.maskOffset+(sourceY+1)*cfg.maskStride]
		for x := 0; x < cfg.width; x++ {
			if maskBit(row, x) {
				img.Pix[y*img.Stride+x*4+3] = 0
			}
		}
	}
}

func fillAlpha(img *image.NRGBA, alpha uint8) {
	for y := 0; y < img.Bounds().Dy(); y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+img.Bounds().Dx()*4]
		for x := 3; x < len(row); x += 4 {
			row[x] = alpha
		}
	}
}

func sourceRow(y int, height int, topDown bool) int {
	if topDown {
		return y
	}
	return height - 1 - y
}

func maskBit(row []byte, x int) bool {
	return row[x/8]&(0x80>>uint(x%8)) != 0
}

func alignedStride(width int, bpp int) (int, error) {
	bits, err := checkedMul(width, bpp)
	if err != nil {
		return 0, err
	}
	return ((bits + 31) / 32) * 4, nil
}

func checkedMul(a int, b int) (int, error) {
	if a < 0 || b < 0 {
		return 0, errors.New("ico: invalid negative size")
	}
	if a != 0 && b > int(^uint(0)>>1)/a {
		return 0, fmt.Errorf("ico: size overflow")
	}
	return a * b, nil
}
