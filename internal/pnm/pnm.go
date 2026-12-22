package pnm

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"strconv"
)

type header struct {
	kind       byte
	width      int
	height     int
	max        int
	rasterFrom int
}

// DecodeConfig reads a PBM, PGM, or PPM image header.
func DecodeConfig(r io.Reader) (image.Config, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return image.Config{}, err
	}

	h, err := parseHeader(data)
	if err != nil {
		return image.Config{}, err
	}

	model := color.GrayModel
	if h.kind == '3' || h.kind == '6' {
		model = color.RGBAModel
	}

	return image.Config{
		ColorModel: model,
		Width:      h.width,
		Height:     h.height,
	}, nil
}

// Decode reads a PBM, PGM, or PPM image.
func Decode(r io.Reader) (image.Image, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}

	h, err := parseHeader(data)
	if err != nil {
		return nil, err
	}

	switch h.kind {
	case '1':
		return decodeASCIIBitmap(data, h)
	case '2':
		return decodeASCIIGray(data, h)
	case '3':
		return decodeASCIIRGB(data, h)
	case '4':
		return decodeRawBitmap(data, h)
	case '5':
		return decodeRawGray(data, h)
	case '6':
		return decodeRawRGB(data, h)
	default:
		return nil, fmt.Errorf("unsupported PNM kind P%c", h.kind)
	}
}

func parseHeader(data []byte) (header, error) {
	p := parser{data: data}

	magic, err := p.nextToken()
	if err != nil {
		return header{}, err
	}
	if len(magic) != 2 || magic[0] != 'P' || magic[1] < '1' || magic[1] > '6' {
		return header{}, fmt.Errorf("unsupported PNM magic %.32q", magic)
	}

	width, err := p.nextPositiveInt("width")
	if err != nil {
		return header{}, err
	}
	height, err := p.nextPositiveInt("height")
	if err != nil {
		return header{}, err
	}
	if width > math.MaxInt/height {
		return header{}, errors.New("PNM dimensions overflow")
	}

	h := header{
		kind:   magic[1],
		width:  width,
		height: height,
		max:    1,
	}

	if h.kind != '1' && h.kind != '4' {
		maxValue, err := p.nextPositiveInt("max value")
		if err != nil {
			return header{}, err
		}
		if maxValue > 65535 {
			return header{}, fmt.Errorf("PNM max value %d exceeds 65535", maxValue)
		}
		h.max = maxValue
	}

	if h.kind == '4' || h.kind == '5' || h.kind == '6' {
		if err := p.consumeRasterDelimiter(); err != nil {
			return header{}, err
		}
		h.rasterFrom = p.pos
	} else {
		h.rasterFrom = p.pos
	}

	return h, nil
}

type parser struct {
	data []byte
	pos  int
}

func (p *parser) nextPositiveInt(name string) (int, error) {
	token, err := p.nextToken()
	if err != nil {
		return 0, fmt.Errorf("missing PNM %s: %w", name, err)
	}

	value, err := strconv.Atoi(token)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("invalid PNM %s %.32q", name, token)
	}
	return value, nil
}

func (p *parser) nextSample(maxValue int) (int, error) {
	token, err := p.nextToken()
	if err != nil {
		return 0, err
	}

	value, err := strconv.Atoi(token)
	if err != nil || value < 0 || value > maxValue {
		return 0, fmt.Errorf("invalid PNM sample %.32q", token)
	}
	return value, nil
}

// nextBit reads one plain PBM sample. Unlike other plain samples, these do not
// need whitespace between them.
func (p *parser) nextBit() (int, error) {
	p.skipSpaceAndComments()
	if p.pos >= len(p.data) {
		return 0, io.ErrUnexpectedEOF
	}

	value := p.data[p.pos]
	if value != '0' && value != '1' {
		return 0, fmt.Errorf("invalid PNM sample %q", value)
	}
	p.pos++
	return int(value - '0'), nil
}

// nextToken returns the next token of any length. Corrupt files can hold very
// long ones, so error messages quote only a prefix.
func (p *parser) nextToken() (string, error) {
	p.skipSpaceAndComments()
	if p.pos >= len(p.data) {
		return "", io.ErrUnexpectedEOF
	}

	start := p.pos
	for p.pos < len(p.data) && !isSpace(p.data[p.pos]) && p.data[p.pos] != '#' {
		p.pos++
	}
	return string(p.data[start:p.pos]), nil
}

func (p *parser) skipSpaceAndComments() {
	for p.pos < len(p.data) {
		if isSpace(p.data[p.pos]) {
			p.pos++
			continue
		}
		if p.data[p.pos] == '#' {
			for p.pos < len(p.data) && p.data[p.pos] != '\n' {
				p.pos++
			}
			continue
		}
		return
	}
}

func (p *parser) consumeRasterDelimiter() error {
	if p.pos >= len(p.data) {
		return io.ErrUnexpectedEOF
	}
	if !isSpace(p.data[p.pos]) {
		return fmt.Errorf("missing PNM raster delimiter before byte %d", p.pos)
	}
	if p.data[p.pos] == '\r' && p.pos+1 < len(p.data) && p.data[p.pos+1] == '\n' {
		p.pos += 2
		return nil
	}
	p.pos++
	return nil
}

func decodeASCIIBitmap(data []byte, h header) (image.Image, error) {
	p := parser{data: data, pos: h.rasterFrom}
	img := image.NewGray(image.Rect(0, 0, h.width, h.height))

	for y := 0; y < h.height; y++ {
		for x := 0; x < h.width; x++ {
			sample, err := p.nextBit()
			if err != nil {
				return nil, fmt.Errorf("missing PBM sample at (%d,%d): %w", x, y, err)
			}
			img.SetGray(x, y, color.Gray{Y: bitmapValue(sample)})
		}
	}

	return img, nil
}

func decodeASCIIGray(data []byte, h header) (image.Image, error) {
	p := parser{data: data, pos: h.rasterFrom}
	img := image.NewGray(image.Rect(0, 0, h.width, h.height))

	for y := 0; y < h.height; y++ {
		for x := 0; x < h.width; x++ {
			sample, err := p.nextSample(h.max)
			if err != nil {
				return nil, fmt.Errorf("missing PGM sample at (%d,%d): %w", x, y, err)
			}
			img.SetGray(x, y, color.Gray{Y: scaleSample(sample, h.max)})
		}
	}

	return img, nil
}

func decodeASCIIRGB(data []byte, h header) (image.Image, error) {
	p := parser{data: data, pos: h.rasterFrom}
	img := image.NewRGBA(image.Rect(0, 0, h.width, h.height))

	for y := 0; y < h.height; y++ {
		for x := 0; x < h.width; x++ {
			r, err := p.nextSample(h.max)
			if err != nil {
				return nil, fmt.Errorf("missing PPM red sample at (%d,%d): %w", x, y, err)
			}
			g, err := p.nextSample(h.max)
			if err != nil {
				return nil, fmt.Errorf("missing PPM green sample at (%d,%d): %w", x, y, err)
			}
			b, err := p.nextSample(h.max)
			if err != nil {
				return nil, fmt.Errorf("missing PPM blue sample at (%d,%d): %w", x, y, err)
			}
			img.SetRGBA(x, y, color.RGBA{
				R: scaleSample(r, h.max),
				G: scaleSample(g, h.max),
				B: scaleSample(b, h.max),
				A: 0xff,
			})
		}
	}

	return img, nil
}

func decodeRawBitmap(data []byte, h header) (image.Image, error) {
	rowBytes := (h.width + 7) / 8
	if rowBytes > math.MaxInt/h.height {
		return nil, errors.New("PNM raster size overflow")
	}
	need := rowBytes * h.height
	raster, err := rawRaster(data, h.rasterFrom, need)
	if err != nil {
		return nil, err
	}

	img := image.NewGray(image.Rect(0, 0, h.width, h.height))
	for y := 0; y < h.height; y++ {
		row := raster[y*rowBytes : (y+1)*rowBytes]
		for x := 0; x < h.width; x++ {
			bit := (row[x/8] >> (7 - (x % 8))) & 1
			img.SetGray(x, y, color.Gray{Y: bitmapValue(int(bit))})
		}
	}

	return img, nil
}

func decodeRawGray(data []byte, h header) (image.Image, error) {
	bytesPerSample := bytesPerRawSample(h.max)
	need, err := rasterSize(h, 1, bytesPerSample)
	if err != nil {
		return nil, err
	}
	raster, err := rawRaster(data, h.rasterFrom, need)
	if err != nil {
		return nil, err
	}

	img := image.NewGray(image.Rect(0, 0, h.width, h.height))
	pos := 0
	for y := 0; y < h.height; y++ {
		for x := 0; x < h.width; x++ {
			sample := readRawSample(raster[pos:], bytesPerSample)
			pos += bytesPerSample
			img.SetGray(x, y, color.Gray{Y: scaleSample(sample, h.max)})
		}
	}

	return img, nil
}

func decodeRawRGB(data []byte, h header) (image.Image, error) {
	bytesPerSample := bytesPerRawSample(h.max)
	need, err := rasterSize(h, 3, bytesPerSample)
	if err != nil {
		return nil, err
	}
	raster, err := rawRaster(data, h.rasterFrom, need)
	if err != nil {
		return nil, err
	}

	img := image.NewRGBA(image.Rect(0, 0, h.width, h.height))
	pos := 0
	for y := 0; y < h.height; y++ {
		for x := 0; x < h.width; x++ {
			r := readRawSample(raster[pos:], bytesPerSample)
			pos += bytesPerSample
			g := readRawSample(raster[pos:], bytesPerSample)
			pos += bytesPerSample
			b := readRawSample(raster[pos:], bytesPerSample)
			pos += bytesPerSample
			img.SetRGBA(x, y, color.RGBA{
				R: scaleSample(r, h.max),
				G: scaleSample(g, h.max),
				B: scaleSample(b, h.max),
				A: 0xff,
			})
		}
	}

	return img, nil
}

func rawRaster(data []byte, offset int, need int) ([]byte, error) {
	if len(data)-offset < need {
		return nil, fmt.Errorf("truncated PNM raster: need %d bytes, have %d", need, len(data)-offset)
	}
	return data[offset : offset+need], nil
}

func rasterSize(h header, channels int, bytesPerSample int) (int, error) {
	pixels := h.width * h.height
	if channels > math.MaxInt/pixels {
		return 0, errors.New("PNM raster size overflow")
	}
	samples := pixels * channels
	if bytesPerSample > math.MaxInt/samples {
		return 0, errors.New("PNM raster size overflow")
	}
	return samples * bytesPerSample, nil
}

func bytesPerRawSample(maxValue int) int {
	if maxValue < 256 {
		return 1
	}
	return 2
}

func readRawSample(data []byte, size int) int {
	if size == 1 {
		return int(data[0])
	}
	return int(data[0])<<8 | int(data[1])
}

func bitmapValue(sample int) uint8 {
	if sample == 1 {
		return 0
	}
	return 255
}

func scaleSample(sample int, maxValue int) uint8 {
	// Raw rasters can hold samples above the declared maximum.
	sample = min(sample, maxValue)
	if maxValue == 255 {
		return uint8(sample)
	}
	return uint8((sample*255 + maxValue/2) / maxValue)
}

func isSpace(b byte) bool {
	switch b {
	case ' ', '\t', '\n', '\r', '\v', '\f':
		return true
	default:
		return false
	}
}
