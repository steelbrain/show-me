package imgdecode

import (
	"image"
	"image/draw"
)

// shrink scales img down to width by height pixels, which must not exceed its
// own size. Each output pixel is the average of the area it covers. Working one
// source row at a time needs far less memory than the scalers in x/image/draw.
func shrink(img image.Image, width int, height int) image.Image {
	bounds := img.Bounds()
	srcWidth, srcHeight := uint64(bounds.Dx()), uint64(bounds.Dy())
	dstWidth, dstHeight := uint64(width), uint64(height)
	area := srcWidth * srcHeight

	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	row := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), 1))
	rowSums := make([]uint64, width*4)
	sums := make([]uint64, width*4)

	// Positions are scaled by the source and destination sizes, so that both
	// source and output pixels have whole-number edges.
	outY := uint64(0)
	for srcY := range srcHeight {
		draw.Draw(row, row.Bounds(), img, bounds.Min.Add(image.Pt(0, int(srcY))), draw.Src)
		clear(rowSums)
		outX := uint64(0)
		for srcX := range srcWidth {
			pixel := row.Pix[srcX*4 : srcX*4+4 : srcX*4+4]
			for from, to := srcX*dstWidth, (srcX+1)*dstWidth; from < to; {
				edge := (outX + 1) * srcWidth
				end := min(to, edge)
				covered := end - from
				sum := rowSums[outX*4 : outX*4+4 : outX*4+4]
				sum[0] += covered * uint64(pixel[0])
				sum[1] += covered * uint64(pixel[1])
				sum[2] += covered * uint64(pixel[2])
				sum[3] += covered * uint64(pixel[3])
				if end == edge {
					outX++
				}
				from = end
			}
		}

		for from, to := srcY*dstHeight, (srcY+1)*dstHeight; from < to; {
			edge := (outY + 1) * srcHeight
			end := min(to, edge)
			for i, value := range rowSums {
				sums[i] += (end - from) * value
			}
			if end == edge {
				out := dst.Pix[int(outY)*dst.Stride:]
				for i, value := range sums {
					out[i] = uint8((value + area/2) / area)
				}
				clear(sums)
				outY++
			}
			from = end
		}
	}
	return dst
}
