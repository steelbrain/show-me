package imgdecode

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/draw"
)

const (
	jpegMarkerTEM  = 0x01
	jpegMarkerRST0 = 0xd0
	jpegMarkerSOI  = 0xd8
	jpegMarkerEOI  = 0xd9
	jpegMarkerSOS  = 0xda
	jpegMarkerAPP1 = 0xe1

	exifOrientationTag = 0x0112
	exifTypeShort      = 3
	orientationNormal  = 1
)

// jpegOrientation returns the EXIF orientation (1 through 8) of a JPEG file, or
// orientationNormal when it is missing or malformed.
func jpegOrientation(data []byte) int {
	pos := 2 // Skip the start of image marker.
	for pos+4 <= len(data) && data[pos] == 0xff {
		marker := data[pos+1]
		switch {
		case marker == 0xff: // Fill byte.
			pos++
			continue
		case marker == jpegMarkerTEM, marker >= jpegMarkerRST0 && marker <= jpegMarkerSOI:
			pos += 2
			continue
		case marker == jpegMarkerSOS, marker == jpegMarkerEOI:
			return orientationNormal
		}

		length := int(binary.BigEndian.Uint16(data[pos+2:]))
		if length < 2 || length > len(data)-pos-2 {
			return orientationNormal
		}
		if marker == jpegMarkerAPP1 {
			segment := data[pos+4 : pos+2+length]
			if exif, ok := bytes.CutPrefix(segment, []byte("Exif\x00\x00")); ok {
				return exifOrientation(exif)
			}
		}
		pos += 2 + length
	}
	return orientationNormal
}

// exifOrientation reads the orientation tag from the first directory of a TIFF
// structure, which is either a whole TIFF file or the body of an EXIF segment.
func exifOrientation(data []byte) int {
	if len(data) < 8 {
		return orientationNormal
	}

	var order binary.ByteOrder
	switch string(data[:4]) {
	case "II*\x00":
		order = binary.LittleEndian
	case "MM\x00*":
		order = binary.BigEndian
	default:
		return orientationNormal
	}

	offset := uint64(order.Uint32(data[4:8]))
	if offset+2 > uint64(len(data)) {
		return orientationNormal
	}
	count := int(order.Uint16(data[offset:]))
	entries := data[offset+2:]
	for ; count > 0 && len(entries) >= 12; count-- {
		if order.Uint16(entries) == exifOrientationTag {
			value := int(order.Uint16(entries[8:]))
			if order.Uint16(entries[2:]) != exifTypeShort || value < 1 || value > 8 {
				return orientationNormal
			}
			return value
		}
		entries = entries[12:]
	}
	return orientationNormal
}

// applyOrientation returns img rotated and mirrored so that it displays upright
// for the given EXIF orientation.
func applyOrientation(img image.Image, orientation int) image.Image {
	if orientation <= orientationNormal || orientation > 8 {
		return img
	}

	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	dstWidth, dstHeight := width, height
	if orientation >= 5 {
		dstWidth, dstHeight = height, width
	}
	dst := image.NewRGBA(image.Rect(0, 0, dstWidth, dstHeight))
	// Convert one source row at a time to avoid a second full-size copy.
	row := image.NewRGBA(image.Rect(0, 0, width, 1))
	for srcY := range height {
		draw.Draw(row, row.Bounds(), img, bounds.Min.Add(image.Pt(0, srcY)), draw.Src)
		for srcX := range width {
			var x, y int
			switch orientation {
			case 2: // Mirrored horizontally.
				x, y = width-1-srcX, srcY
			case 3: // Rotated 180 degrees.
				x, y = width-1-srcX, height-1-srcY
			case 4: // Mirrored vertically.
				x, y = srcX, height-1-srcY
			case 5: // Mirrored along the top-left diagonal.
				x, y = srcY, srcX
			case 6: // Needs a 90 degree clockwise turn.
				x, y = height-1-srcY, srcX
			case 7: // Mirrored along the top-right diagonal.
				x, y = height-1-srcY, width-1-srcX
			case 8: // Needs a 90 degree counterclockwise turn.
				x, y = srcY, width-1-srcX
			}
			to := y*dst.Stride + x*4
			copy(dst.Pix[to:to+4], row.Pix[srcX*4:srcX*4+4])
		}
	}
	return dst
}
