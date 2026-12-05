// Package fitting fits what a program hands a graphics device to what the device can take: a
// picture larger than its largest texture is shrunk, and a mesh with more vertices than its
// indices can number is split. Backends call it when they upload, never per frame.
package fitting

import "image"

// channels is how many bytes make one pixel of an image.NRGBA: red, green, blue and opacity.
const channels = 4

// Shrink returns the picture scaled down so neither side is longer than largestSide, keeping its
// shape, or the picture itself when it already fits. Each new pixel is the average of the area of
// the picture it covers, weighted by opacity, so a flat colour stays flat and a transparent
// pixel lends no colour to its neighbours.
func Shrink(picture *image.NRGBA, largestSide int) *image.NRGBA {
	width, height := picture.Rect.Dx(), picture.Rect.Dy()
	longest := max(width, height)
	if longest <= largestSide {
		return picture
	}
	targetWidth := max(width*largestSide/longest, 1)
	targetHeight := max(height*largestSide/longest, 1)
	shrunk := image.NewNRGBA(image.Rect(0, 0, targetWidth, targetHeight))
	factor := width / targetWidth
	if factor*targetWidth == width && factor*targetHeight == height {
		averageBlocks(picture, shrunk, factor)
		return shrunk
	}
	averageAreas(picture, shrunk)
	return shrunk
}

// averageBlocks shrinks by a whole factor: each new pixel is a square of factor×factor pixels,
// so no pixel is shared between two and no weights are needed. It is the cheap path.
func averageBlocks(picture, shrunk *image.NRGBA, factor int) {
	sums := make([]float32, shrunk.Rect.Dx()*channels)
	area := float32(factor * factor)
	blockBytes := factor * channels
	for row := range shrunk.Rect.Dy() {
		clear(sums)
		for y := row * factor; y < (row+1)*factor; y++ {
			pixels := rowPixels(picture, y)
			for start := 0; start < len(sums); start += channels {
				column := start / channels
				addBlock(sums[start:start+channels], pixels[column*blockBytes:(column+1)*blockBytes])
			}
		}
		storeRow(shrunk, row, sums, area)
	}
}

// addBlock adds a run of whole pixels into one sum, each colour weighted by its opacity. Whole
// numbers until the end: a byte times a byte, summed, is exact and cheaper than floats.
func addBlock(sum []float32, pixels []byte) {
	var red, green, blue, opacity uint64
	for start := 0; start+channels <= len(pixels); start += channels {
		pixel := pixels[start : start+channels]
		alpha := uint64(pixel[3])
		red += uint64(pixel[0]) * alpha
		green += uint64(pixel[1]) * alpha
		blue += uint64(pixel[2]) * alpha
		opacity += alpha
	}
	sum[0] += float32(red)
	sum[1] += float32(green)
	sum[2] += float32(blue)
	sum[3] += float32(opacity)
}

// averageAreas shrinks by any factor. A pixel of the picture can straddle two new pixels; its
// share of each is the part of it that falls there (coverage).
func averageAreas(picture, shrunk *image.NRGBA) {
	width, height := picture.Rect.Dx(), picture.Rect.Dy()
	targetWidth := shrunk.Rect.Dx()
	columns, rows := coverageOf(width, targetWidth), coverageOf(height, shrunk.Rect.Dy())
	area := float32(width) / float32(targetWidth) * float32(height) / float32(shrunk.Rect.Dy())
	line := make([]float32, targetWidth*channels)
	current, next := make([]float32, len(line)), make([]float32, len(line))
	row := 0
	for y := range height {
		sumLine(picture, y, columns, line)
		if int(rows.first[y]) > row { // a pixel spans two rows at most, so the row moves by one
			storeRow(shrunk, row, current, area)
			current, next = next, current
			clear(next)
			row++
		}
		share := rows.share[y]
		for index, value := range line {
			current[index] += value * share
			next[index] += value * (1 - share)
		}
	}
	storeRow(shrunk, row, current, area)
}

// sumLine adds one row of the picture into line, a row of new pixels, each pixel split between
// the one or two new pixels it falls in.
func sumLine(picture *image.NRGBA, y int, columns coverage, line []float32) {
	clear(line)
	pixels := rowPixels(picture, y)
	last := len(line) - channels
	for x := range picture.Rect.Dx() {
		cell, share := int(columns.first[x])*channels, columns.share[x]
		addPixel(line[cell:], pixels[x*channels:], share)
		if cell < last {
			addPixel(line[cell+channels:], pixels[x*channels:], 1-share)
		}
	}
}

// coverage says, for each pixel along one side of a picture, the new pixel it starts in and the
// share of it that falls there; the rest falls in the next new pixel. When shrinking, a pixel is
// never wider than a new one, so it never reaches a third.
type coverage struct {
	first []int32
	share []float32
}

func coverageOf(side, targetSide int) coverage {
	scale := float64(targetSide) / float64(side)
	cover := coverage{first: make([]int32, side), share: make([]float32, side)}
	for index := range side {
		start, end := float64(index)*scale, float64(index+1)*scale
		cell := int(start)
		cover.first[index] = int32(cell)
		cover.share[index] = float32((min(end, float64(cell+1)) - start) / scale)
	}
	return cover
}

// rowPixels is the bytes of one row of the picture, wherever its rectangle starts.
func rowPixels(picture *image.NRGBA, y int) []byte {
	start := picture.PixOffset(picture.Rect.Min.X, picture.Rect.Min.Y+y)
	return picture.Pix[start : start+picture.Rect.Dx()*channels]
}

// addPixel adds a share of one pixel into a sum, its colour weighted by its opacity: a
// transparent pixel's colour is never seen, so it must not tint the average.
func addPixel(sum []float32, pixel []byte, share float32) {
	opacity := float32(pixel[3]) * share
	sum[0] += float32(pixel[0]) * opacity
	sum[1] += float32(pixel[1]) * opacity
	sum[2] += float32(pixel[2]) * opacity
	sum[3] += opacity
}

// storeRow writes a row of sums as the new picture's pixels: the opacity averaged over the area,
// the colour averaged over the opacity.
func storeRow(shrunk *image.NRGBA, row int, sums []float32, area float32) {
	pixels := rowPixels(shrunk, row)
	for start := 0; start < len(sums); start += channels {
		opacity := sums[start+3]
		pixels[start+3] = toByte(opacity / area)
		if opacity == 0 {
			continue // nothing seen here: the colour stays zero, as transparent pixels are made
		}
		pixels[start] = toByte(sums[start] / opacity)
		pixels[start+1] = toByte(sums[start+1] / opacity)
		pixels[start+2] = toByte(sums[start+2] / opacity)
	}
}

// toByte rounds an average to the nearest byte; sums of floats can stray a little past 255.
func toByte(value float32) byte {
	return byte(min(value+0.5, 255))
}
