// Package tga decodes common Truevision TGA images.
package tga

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
)

const (
	headerSize         = 18
	imageTypeMapped    = 1
	imageTypeRGB       = 2
	imageTypeGray      = 3
	imageTypeRLEMapped = 9
	imageTypeRLERGB    = 10
	imageTypeRLEGray   = 11
	originRight        = 1 << 4
	originTop          = 1 << 5
)

// ErrColorMapped reports a TGA image that stores palette indexes.
var ErrColorMapped = errors.New("tga: color-mapped images are not supported")

// DecodeConfig reads a TGA image header.
func DecodeConfig(r io.Reader) (image.Config, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return image.Config{}, err
	}
	cfg, _, err := parseHeader(data)
	return cfg, err
}

// Decode reads a TGA image.
func Decode(r io.Reader) (image.Image, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	_, h, err := parseHeader(data)
	if err != nil {
		return nil, err
	}
	if !h.rle {
		if err := validateUncompressedRaster(data, h); err != nil {
			return nil, err
		}
	}

	img := image.NewNRGBA(image.Rect(0, 0, h.width, h.height))
	pixelCount, err := checkedMul(h.width, h.height)
	if err != nil {
		return nil, err
	}

	offset := h.pixelOffset
	if h.rle {
		if err := decodeRLE(data, &offset, h, pixelCount, img); err != nil {
			return nil, err
		}
		return img, nil
	}

	for index := 0; index < pixelCount; index++ {
		c, err := readPixel(data, &offset, h)
		if err != nil {
			return nil, err
		}
		setPixel(img, h, index, c)
	}
	return img, nil
}

// Is reports whether data starts with a supported TGA header.
func Is(data []byte) bool {
	_, _, err := parseHeader(data)
	return err == nil
}

// IsColorMapped reports whether data starts with a color-mapped TGA header.
func IsColorMapped(data []byte) bool {
	return len(data) >= headerSize && data[1] == 1 &&
		(data[2] == imageTypeMapped || data[2] == imageTypeRLEMapped)
}

type header struct {
	width       int
	height      int
	depth       int
	alphaBits   int
	pixelOffset int
	rle         bool
	grayscale   bool
	topDown     bool
	rightToLeft bool
}

func parseHeader(data []byte) (image.Config, header, error) {
	if len(data) < headerSize {
		return image.Config{}, header{}, io.ErrUnexpectedEOF
	}
	if data[1] != 0 {
		return image.Config{}, header{}, ErrColorMapped
	}

	imageType := data[2]
	h := header{
		width:       int(binary.LittleEndian.Uint16(data[12:14])),
		height:      int(binary.LittleEndian.Uint16(data[14:16])),
		depth:       int(data[16]),
		alphaBits:   int(data[17] & 0x0f),
		pixelOffset: headerSize + int(data[0]),
		rle:         imageType == imageTypeRLERGB || imageType == imageTypeRLEGray,
		grayscale:   imageType == imageTypeGray || imageType == imageTypeRLEGray,
		topDown:     data[17]&originTop != 0,
		rightToLeft: data[17]&originRight != 0,
	}
	if h.width <= 0 || h.height <= 0 {
		return image.Config{}, header{}, errors.New("tga: invalid dimensions")
	}
	if data[17]&0xc0 != 0 {
		return image.Config{}, header{}, errors.New("tga: interleaved images are not supported")
	}
	if h.pixelOffset < headerSize || h.pixelOffset > len(data) {
		return image.Config{}, header{}, io.ErrUnexpectedEOF
	}

	switch imageType {
	case imageTypeRGB, imageTypeRLERGB:
		if h.depth != 16 && h.depth != 24 && h.depth != 32 {
			return image.Config{}, header{}, errors.New("tga: unsupported true-color bit depth")
		}
	case imageTypeGray, imageTypeRLEGray:
		if h.depth != 8 {
			return image.Config{}, header{}, errors.New("tga: unsupported grayscale bit depth")
		}
	default:
		return image.Config{}, header{}, errors.New("tga: unsupported image type")
	}

	return image.Config{ColorModel: color.NRGBAModel, Width: h.width, Height: h.height}, h, nil
}

func validateUncompressedRaster(data []byte, h header) error {
	pixelCount, err := checkedMul(h.width, h.height)
	if err != nil {
		return err
	}
	pixelBytes, err := checkedMul(pixelCount, h.pixelSize())
	if err != nil {
		return err
	}
	if pixelBytes > len(data)-h.pixelOffset {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func decodeRLE(data []byte, offset *int, h header, pixelCount int, img *image.NRGBA) error {
	index := 0
	for index < pixelCount {
		if *offset >= len(data) {
			return io.ErrUnexpectedEOF
		}
		packet := data[*offset]
		*offset += 1
		count := int(packet&0x7f) + 1
		if count > pixelCount-index {
			return errors.New("tga: RLE packet exceeds image bounds")
		}

		if packet&0x80 != 0 {
			c, err := readPixel(data, offset, h)
			if err != nil {
				return err
			}
			for i := 0; i < count; i++ {
				setPixel(img, h, index, c)
				index++
			}
			continue
		}

		for i := 0; i < count; i++ {
			c, err := readPixel(data, offset, h)
			if err != nil {
				return err
			}
			setPixel(img, h, index, c)
			index++
		}
	}
	return nil
}

func readPixel(data []byte, offset *int, h header) (color.NRGBA, error) {
	size := h.pixelSize()
	if size > len(data)-*offset {
		return color.NRGBA{}, io.ErrUnexpectedEOF
	}
	pixel := data[*offset : *offset+size]
	*offset += size

	switch {
	case h.grayscale:
		return color.NRGBA{R: pixel[0], G: pixel[0], B: pixel[0], A: 0xff}, nil
	case h.depth == 16:
		value := binary.LittleEndian.Uint16(pixel)
		alpha := uint8(0xff)
		if h.alphaBits > 0 && value&0x8000 == 0 {
			alpha = 0
		}
		return color.NRGBA{
			R: scale5((value >> 10) & 0x1f),
			G: scale5((value >> 5) & 0x1f),
			B: scale5(value & 0x1f),
			A: alpha,
		}, nil
	case h.depth == 24:
		return color.NRGBA{R: pixel[2], G: pixel[1], B: pixel[0], A: 0xff}, nil
	case h.depth == 32:
		alpha := uint8(0xff)
		if h.alphaBits > 0 {
			alpha = pixel[3]
		}
		return color.NRGBA{R: pixel[2], G: pixel[1], B: pixel[0], A: alpha}, nil
	default:
		return color.NRGBA{}, errors.New("tga: unsupported pixel depth")
	}
}

func (h header) pixelSize() int {
	return h.depth / 8
}

func setPixel(img *image.NRGBA, h header, index int, c color.NRGBA) {
	fileY := index / h.width
	fileX := index % h.width
	x := fileX
	y := fileY
	if h.rightToLeft {
		x = h.width - 1 - fileX
	}
	if !h.topDown {
		y = h.height - 1 - fileY
	}
	offset := y*img.Stride + x*4
	img.Pix[offset+0] = c.R
	img.Pix[offset+1] = c.G
	img.Pix[offset+2] = c.B
	img.Pix[offset+3] = c.A
}

func scale5(value uint16) uint8 {
	return uint8((value*255 + 15) / 31)
}

func checkedMul(a int, b int) (int, error) {
	if a < 0 || b < 0 {
		return 0, errors.New("tga: invalid negative size")
	}
	if a != 0 && b > int(^uint(0)>>1)/a {
		return 0, fmt.Errorf("tga: size overflow")
	}
	return a * b, nil
}
