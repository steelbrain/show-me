package imgdecode

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"

	_ "image/gif"
	_ "image/jpeg"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"

	"github.com/steelbrain/show-me/internal/ico"
	"github.com/steelbrain/show-me/internal/pnm"
	"github.com/steelbrain/show-me/internal/tga"
)

const (
	DefaultMaxBytes  int64 = 100 << 20
	DefaultMaxPixels int64 = 64_000_000
)

// Options controls defensive limits for decoding untrusted image input.
type Options struct {
	MaxBytes   int64
	MaxPixels  int64
	Background Background
	// Resize picks the size to send for an image of the given size. The image is
	// only ever made smaller. Nil keeps the full size.
	Resize func(width int, height int) (int, int)
}

// Background describes an optional color to composite behind transparent input.
type Background struct {
	Enabled bool
	Color   color.NRGBA
}

// Result is a decoded image normalized to PNG for terminal transfer. Width and
// Height are its size before any resizing.
type Result struct {
	PNG    []byte
	Format string
	Width  int
	Height int
}

// DecodeToPNG reads, validates, decodes, and re-encodes an image as PNG.
func DecodeToPNG(r io.Reader, opts Options) (Result, error) {
	opts = normalizeOptions(opts)

	data, err := readLimited(r, opts.MaxBytes)
	if err != nil {
		return Result{}, err
	}
	if len(data) == 0 {
		return Result{}, errors.New("image input is empty")
	}

	cfg, format, err := decodeConfig(data)
	if err != nil {
		return Result{}, err
	}
	if err := validateConfig(cfg, opts.MaxPixels); err != nil {
		return Result{}, err
	}

	img, err := decodeImage(data, cfg, format, opts.MaxPixels)
	if err != nil {
		return Result{}, err
	}
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	if opts.Resize != nil {
		toWidth, toHeight := opts.Resize(width, height)
		toWidth = min(max(toWidth, 1), width)
		toHeight = min(max(toHeight, 1), height)
		if toWidth < width || toHeight < height {
			img = shrink(img, toWidth, toHeight)
		}
	}
	if opts.Background.Enabled {
		img = flattenBackground(img, opts.Background.Color)
	}

	var out bytes.Buffer
	if err := encodePNG(&out, img); err != nil {
		return Result{}, fmt.Errorf("encode PNG: %w", err)
	}

	return Result{
		PNG:    out.Bytes(),
		Format: format,
		Width:  width,
		Height: height,
	}, nil
}

// encodePNG favors speed over size: the output is sent once and not stored, and
// default compression takes several times longer on large photos.
func encodePNG(w io.Writer, img image.Image) error {
	switch img.(type) {
	case *image.YCbCr, *image.CMYK:
		// The PNG encoder reads these through a slow per-pixel interface.
		bounds := img.Bounds()
		rgba := image.NewRGBA(bounds)
		draw.Draw(rgba, bounds, img, bounds.Min, draw.Src)
		img = rgba
	}
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	return encoder.Encode(w, img)
}

// ParseBackground parses a background color name or hex value.
func ParseBackground(value string) (Background, error) {
	normalized := strings.ToLower(strings.TrimSpace(value))
	switch normalized {
	case "", "none", "transparent":
		return Background{}, nil
	case "black":
		return opaqueBackground(0x00, 0x00, 0x00), nil
	case "white":
		return opaqueBackground(0xff, 0xff, 0xff), nil
	case "red":
		return opaqueBackground(0xff, 0x00, 0x00), nil
	case "green":
		return opaqueBackground(0x00, 0x80, 0x00), nil
	case "blue":
		return opaqueBackground(0x00, 0x00, 0xff), nil
	case "yellow":
		return opaqueBackground(0xff, 0xff, 0x00), nil
	case "cyan":
		return opaqueBackground(0x00, 0xff, 0xff), nil
	case "magenta":
		return opaqueBackground(0xff, 0x00, 0xff), nil
	case "gray", "grey":
		return opaqueBackground(0x80, 0x80, 0x80), nil
	}

	bg, err := parseHexBackground(normalized)
	if err != nil {
		return Background{}, fmt.Errorf("invalid background %q", value)
	}
	return bg, nil
}

// SupportedFormats returns the raster formats decoded by this package.
func SupportedFormats() []string {
	formats := []string{"bmp", "cur", "gif", "heic", "heif", "ico", "jpeg", "jpg", "pbm", "pgm", "png", "pnm", "ppm", "tga", "tif", "tiff", "webp"}
	sort.Strings(formats)
	return formats
}

func normalizeOptions(opts Options) Options {
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = DefaultMaxBytes
	}
	if opts.MaxPixels <= 0 {
		opts.MaxPixels = DefaultMaxPixels
	}
	return opts
}

func flattenBackground(img image.Image, bg color.NRGBA) image.Image {
	bounds := img.Bounds()
	dst := image.NewRGBA(bounds)
	draw.Draw(dst, bounds, &image.Uniform{C: bg}, image.Point{}, draw.Src)
	draw.Draw(dst, bounds, img, bounds.Min, draw.Over)
	return dst
}

func opaqueBackground(r uint8, g uint8, b uint8) Background {
	return Background{
		Enabled: true,
		Color: color.NRGBA{
			R: r,
			G: g,
			B: b,
			A: 0xff,
		},
	}
}

func parseHexBackground(value string) (Background, error) {
	hexValue := strings.TrimPrefix(value, "#")
	switch len(hexValue) {
	case 3:
		r, err := parseRepeatedHexByte(hexValue[0])
		if err != nil {
			return Background{}, err
		}
		g, err := parseRepeatedHexByte(hexValue[1])
		if err != nil {
			return Background{}, err
		}
		b, err := parseRepeatedHexByte(hexValue[2])
		if err != nil {
			return Background{}, err
		}
		return Background{Enabled: true, Color: color.NRGBA{R: r, G: g, B: b, A: 0xff}}, nil
	case 4:
		r, err := parseRepeatedHexByte(hexValue[0])
		if err != nil {
			return Background{}, err
		}
		g, err := parseRepeatedHexByte(hexValue[1])
		if err != nil {
			return Background{}, err
		}
		b, err := parseRepeatedHexByte(hexValue[2])
		if err != nil {
			return Background{}, err
		}
		a, err := parseRepeatedHexByte(hexValue[3])
		if err != nil {
			return Background{}, err
		}
		return Background{Enabled: true, Color: color.NRGBA{R: r, G: g, B: b, A: a}}, nil
	case 6:
		return parseLongHexBackground(hexValue, false)
	case 8:
		return parseLongHexBackground(hexValue, true)
	default:
		return Background{}, errors.New("invalid hex background length")
	}
}

func parseLongHexBackground(value string, withAlpha bool) (Background, error) {
	r, err := parseHexByte(value[0:2])
	if err != nil {
		return Background{}, err
	}
	g, err := parseHexByte(value[2:4])
	if err != nil {
		return Background{}, err
	}
	b, err := parseHexByte(value[4:6])
	if err != nil {
		return Background{}, err
	}

	a := uint8(0xff)
	if withAlpha {
		a, err = parseHexByte(value[6:8])
		if err != nil {
			return Background{}, err
		}
	}

	return Background{Enabled: true, Color: color.NRGBA{R: r, G: g, B: b, A: a}}, nil
}

func parseRepeatedHexByte(value byte) (uint8, error) {
	n, err := strconv.ParseUint(string([]byte{value, value}), 16, 8)
	if err != nil {
		return 0, err
	}
	return uint8(n), nil
}

func parseHexByte(value string) (uint8, error) {
	n, err := strconv.ParseUint(value, 16, 8)
	if err != nil {
		return 0, err
	}
	return uint8(n), nil
}

func readLimited(r io.Reader, maxBytes int64) ([]byte, error) {
	limit := maxBytes + 1
	if maxBytes == math.MaxInt64 {
		limit = maxBytes
	}

	var buf bytes.Buffer
	n, err := buf.ReadFrom(io.LimitReader(r, limit))
	if err != nil {
		return nil, err
	}
	if n > maxBytes {
		return nil, fmt.Errorf("image exceeds byte limit of %d", maxBytes)
	}
	return buf.Bytes(), nil
}

func decodeConfig(data []byte) (image.Config, string, error) {
	if isPNM(data) {
		cfg, err := pnm.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return image.Config{}, "", err
		}
		return cfg, "pnm", nil
	}
	if ico.Is(data) {
		return ico.DecodeConfig(bytes.NewReader(data))
	}
	if tga.Is(data) {
		cfg, err := tga.DecodeConfig(bytes.NewReader(data))
		return cfg, "tga", err
	}

	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		if tga.IsColorMapped(data) {
			return image.Config{}, "", tga.ErrColorMapped
		}
		return image.Config{}, "", err
	}
	return cfg, format, nil
}

func validateConfig(cfg image.Config, maxPixels int64) error {
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return fmt.Errorf("invalid image dimensions %dx%d", cfg.Width, cfg.Height)
	}

	width := int64(cfg.Width)
	height := int64(cfg.Height)
	if width > math.MaxInt64/height {
		return fmt.Errorf("image dimensions %dx%d overflow pixel count", cfg.Width, cfg.Height)
	}

	pixels := width * height
	if pixels > maxPixels {
		return fmt.Errorf("image has %d pixels, over limit of %d", pixels, maxPixels)
	}

	return nil
}

func decodeImage(data []byte, cfg image.Config, format string, maxPixels int64) (image.Image, error) {
	if isPNM(data) {
		img, err := pnm.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		return img, nil
	}
	if ico.Is(data) {
		// Corrupt entries are skipped only after decoding, and many entries can
		// point at the same data, so the limit covers all attempts together.
		remaining := maxPixels
		img, _, err := ico.Decode(bytes.NewReader(data), func(cfg image.Config) error {
			if err := validateConfig(cfg, maxPixels); err != nil {
				return err
			}
			remaining -= int64(cfg.Width) * int64(cfg.Height)
			if remaining < 0 {
				return fmt.Errorf("icon entries exceed the limit of %d pixels", maxPixels)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		return img, nil
	}
	if tga.Is(data) {
		img, err := tga.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		return img, nil
	}

	if format == "heic" {
		return decodeHEIC(data, cfg, maxPixels)
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		if isAnimatedWebP(data) {
			return nil, errAnimatedWebP
		}
		return nil, err
	}
	switch format {
	case "gif":
		return expandToCanvas(img, cfg.Width, cfg.Height), nil
	case "jpeg":
		return applyOrientation(img, jpegOrientation(data)), nil
	case "tiff":
		return applyOrientation(img, exifOrientation(data)), nil
	case "webp":
		return convertWebP(img), nil
	default:
		return img, nil
	}
}

// expandToCanvas places a GIF frame on its full canvas. A frame may cover only
// part of the canvas, and the decoder returns just that part.
func expandToCanvas(img image.Image, width int, height int) image.Image {
	canvas := image.Rect(0, 0, width, height)
	if img.Bounds() == canvas {
		return img
	}
	dst := image.NewRGBA(canvas)
	draw.Draw(dst, img.Bounds(), img, img.Bounds().Min, draw.Src)
	return dst
}

func isPNM(data []byte) bool {
	return len(data) >= 2 && data[0] == 'P' && data[1] >= '1' && data[1] <= '6'
}
