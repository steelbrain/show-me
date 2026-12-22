package imgdecode

import (
	"errors"
	"image"
)

var errAnimatedWebP = errors.New("animated WebP images are not supported")

// isAnimatedWebP reports whether data starts with the header of an animated WebP
// file: a RIFF container whose first chunk has the animation flag set.
func isAnimatedWebP(data []byte) bool {
	const animationFlag = 1 << 1
	return len(data) > 20 && string(data[:4]) == "RIFF" && string(data[8:16]) == "WEBPVP8X" &&
		data[20]&animationFlag != 0
}

// convertWebP converts lossy WebP colors to RGB. WebP stores luma from 16 to 235
// and chroma from 16 to 240, but the decoder returns the samples in Go's YCbCr
// types, which use the full range. Without this, black and white turn gray.
func convertWebP(img image.Image) image.Image {
	var ycbcr *image.YCbCr
	var alpha *image.NYCbCrA
	switch src := img.(type) {
	case *image.YCbCr:
		ycbcr = src
	case *image.NYCbCrA:
		ycbcr, alpha = &src.YCbCr, src
	default:
		return img // Lossless images are already RGB.
	}

	bounds := ycbcr.Bounds()
	dst := image.NewNRGBA(bounds)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		to := dst.PixOffset(bounds.Min.X, y)
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			chroma := ycbcr.COffset(x, y)
			pixel := dst.Pix[to : to+4 : to+4]
			pixel[0], pixel[1], pixel[2] = webPToRGB(ycbcr.Y[ycbcr.YOffset(x, y)], ycbcr.Cb[chroma], ycbcr.Cr[chroma])
			pixel[3] = 0xff
			if alpha != nil {
				pixel[3] = alpha.A[alpha.AOffset(x, y)]
			}
			to += 4
		}
	}
	return dst
}

// webPToRGB uses the same fixed-point BT.601 conversion as libwebp.
func webPToRGB(y uint8, cb uint8, cr uint8) (uint8, uint8, uint8) {
	luma := int(y) * 19077 >> 8
	u, v := int(cb), int(cr)
	return clampWebP(luma + v*26149>>8 - 14234),
		clampWebP(luma - u*6419>>8 - v*13320>>8 + 8708),
		clampWebP(luma + u*33050>>8 - 17685)
}

func clampWebP(value int) uint8 {
	return uint8(min(max(value>>6, 0), 0xff))
}
