package imgdecode

import (
	"bytes"
	"image"
	"math"

	"github.com/gen2brain/h265/heic"
)

const (
	// heicPadding is the most that HEVC block alignment adds to either side.
	heicPadding = 64
	// heicThreads bounds memory: each thread can hold a tile as large as the
	// pixel limit before the decoder rejects tiles that do not fit the image.
	heicThreads = 4
)

// decodeHEIC decodes a HEIC image upright. HEIC files hold their rotation in the
// container, so the EXIF orientation must not be applied as well.
func decodeHEIC(data []byte, cfg image.Config, maxPixels int64) (image.Image, error) {
	// The decoder's limit covers coded pixels, including padding that is cropped
	// from the result, so an image just inside maxPixels needs some room.
	padded := (int64(cfg.Width) + heicPadding) * (int64(cfg.Height) + heicPadding)
	limit := min(max(maxPixels, padded), math.MaxInt)
	return heic.Decode(bytes.NewReader(data), heic.Options{
		AutoRotate:     true,
		FrameSizeLimit: int(limit),
		Threads:        heicThreads,
	})
}
