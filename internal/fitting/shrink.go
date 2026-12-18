// Package fitting fits what a program hands a graphics device to what the device can take: a
// picture larger than its largest texture is shrunk (Pictures keeps the copy), and a mesh with
// more vertices than its indices can number is split. Backends call it when they upload, never
// per frame.
package fitting

import "image"

// channels is how many bytes make one pixel of an image.NRGBA: red, green, blue and opacity.
const channels = 4

// colourWeightsPerOpacity is how much more a step of opacity weighs a pixel's colour than the
// pixel's mere presence does. Every pixel's colour weighs its opacity times this, plus one: where
// some opacity is seen, the colour is its opacity-weighted average to within an eighth of a step;
// where none is, it is the plain average, so a cut-out's transparent edge keeps the colour it was
// painted in and smooth sampling shows no dark fringe (stb_image_resize does the same).
const colourWeightsPerOpacity = 4096

// shrink returns the picture scaled down so neither side is longer than largestSide, keeping its
// shape, or the picture itself when it already fits. Each new pixel is the average of the area of
// the picture it covers, weighted by opacity, so a flat colour stays flat and a transparent
// pixel lends next to no colour to its neighbours (colourWeightsPerOpacity).
func shrink(picture *image.NRGBA, largestSide int) *image.NRGBA {
	width, height := picture.Rect.Dx(), picture.Rect.Dy()
	if max(width, height) <= largestSide {
		return picture
	}
	targetWidth, targetHeight := FittedSize(width, height, largestSide)
	shrunk := image.NewNRGBA(image.Rect(0, 0, targetWidth, targetHeight))
	factor := width / targetWidth
	if factor*targetWidth == width && factor*targetHeight == height {
		averageBlocks(picture, shrunk, factor)
		return shrunk
	}
	averageAreas(picture, shrunk)
	return shrunk
}

// FittedSize is the size of a width × height picture scaled down, keeping its shape, so neither
// side is longer than largestSide; its own size when it already fits. The products are worked out
// in 64 bits: a 524,288-pixel strip times a 4,096 side passes what a 32-bit int holds (386, 32-bit
// ARM, TinyGo on the 3DS).
func FittedSize(width, height, largestSide int) (fittedWidth, fittedHeight int) {
	longest := max(width, height)
	if longest <= largestSide {
		return width, height
	}
	scaled := func(side int) int { return max(int(int64(side)*int64(largestSide)/int64(longest)), 1) }
	return scaled(width), scaled(height)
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

// addBlock adds a run of whole pixels into one sum, each colour weighted by its opacity
// (colourWeightsPerOpacity). Whole numbers until the end: exact, and cheaper than floats.
func addBlock(sum []float32, pixels []byte) {
	var red, green, blue, opacity uint64
	for start := 0; start+channels <= len(pixels); start += channels {
		pixel := pixels[start : start+channels]
		weight := uint64(pixel[3])*colourWeightsPerOpacity + 1
		red += uint64(pixel[0]) * weight
		green += uint64(pixel[1]) * weight
		blue += uint64(pixel[2]) * weight
		opacity += uint64(pixel[3])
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

// addPixel adds a share of one pixel into a sum, its colour weighted by its opacity
// (colourWeightsPerOpacity): a transparent pixel's colour is not seen, so it must not tint a
// visible average.
func addPixel(sum []float32, pixel []byte, share float32) {
	opacity := float32(pixel[3]) * share
	weight := opacity*colourWeightsPerOpacity + share
	sum[0] += float32(pixel[0]) * weight
	sum[1] += float32(pixel[1]) * weight
	sum[2] += float32(pixel[2]) * weight
	sum[3] += opacity
}

// storeRow writes a row of sums as the new picture's pixels: the opacity averaged over the area,
// the colour over its weights, which add up to the opacity times colourWeightsPerOpacity plus the
// area.
func storeRow(shrunk *image.NRGBA, row int, sums []float32, area float32) {
	pixels := rowPixels(shrunk, row)
	for start := 0; start < len(sums); start += channels {
		opacity := sums[start+3]
		pixels[start+3] = toByte(opacity / area)
		weights := opacity*colourWeightsPerOpacity + area
		pixels[start] = toByte(sums[start] / weights)
		pixels[start+1] = toByte(sums[start+1] / weights)
		pixels[start+2] = toByte(sums[start+2] / weights)
	}
}

// toByte rounds an average to the nearest byte; sums of floats can stray a little past 255.
func toByte(value float32) byte {
	return byte(min(value+0.5, 255))
}
