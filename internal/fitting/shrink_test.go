package fitting

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"testing"
)

func flatPicture(width, height int, shade color.NRGBA) *image.NRGBA {
	picture := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			picture.SetNRGBA(x, y, shade)
		}
	}
	return picture
}

func TestAPictureThatFitsIsReturnedAsItIs(test *testing.T) {
	picture := flatPicture(8, 4, color.NRGBA{R: 10, A: 255})
	if Shrink(picture, 8) != picture {
		test.Error("a picture within the largest side was copied")
	}
}

func TestAShrunkPictureKeepsItsShapeWithinTheLargestSide(test *testing.T) {
	shrunk := Shrink(flatPicture(16, 8, color.NRGBA{A: 255}), 4)
	if shrunk.Rect.Dx() != 4 || shrunk.Rect.Dy() != 2 {
		test.Errorf("16×8 into 4 gave %v, want 4×2", shrunk.Rect.Size())
	}
}

func TestAFlatColourStaysFlatAtAnyFactor(test *testing.T) {
	shade := color.NRGBA{R: 200, G: 100, B: 50, A: 180}
	sizes := []struct{ side, largest int }{{16, 4}, {10, 4}, {1000, 3}, {7, 6}}
	for _, size := range sizes {
		shrunk := Shrink(flatPicture(size.side, size.side, shade), size.largest)
		for y := range shrunk.Rect.Dy() {
			for x := range shrunk.Rect.Dx() {
				if got := shrunk.NRGBAAt(x, y); got != shade {
					test.Fatalf("%d into %d: pixel %d,%d is %v, want %v", size.side, size.largest, x, y, got, shade)
				}
			}
		}
	}
}

func TestATransparentPixelLendsNoColour(test *testing.T) {
	picture := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	picture.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	picture.SetNRGBA(1, 0, color.NRGBA{G: 255, A: 0}) // green nobody sees
	got := Shrink(picture, 1).NRGBAAt(0, 0)
	if want := (color.NRGBA{R: 255, A: 128}); got != want {
		test.Errorf("red beside a transparent pixel averaged to %v, want %v", got, want)
	}
}

// A whole factor takes the cheap path; it must give what the general one gives.
func TestTheCheapPathAveragesAsTheGeneralOneDoes(test *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	picture := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for index := range picture.Pix {
		picture.Pix[index] = byte(random.IntN(256))
	}
	cheap := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	general := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	averageBlocks(picture, cheap, 4)
	averageAreas(picture, general)
	for index := range cheap.Pix {
		if difference := int(cheap.Pix[index]) - int(general.Pix[index]); difference < -1 || difference > 1 {
			test.Fatalf("byte %d: cheap path %d, general %d", index, cheap.Pix[index], general.Pix[index])
		}
	}
}

func TestAPixelSplitBetweenTwoNewPixelsCountsInBothByItsShare(test *testing.T) {
	picture := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	for x, shade := range []byte{0, 255, 0} {
		picture.SetNRGBA(x, 0, color.NRGBA{R: shade, A: 255})
	}
	shrunk := Shrink(picture, 2) // the middle pixel falls half in each new one
	for x := range 2 {
		if got := shrunk.NRGBAAt(x, 0).R; got != 85 {
			test.Errorf("new pixel %d is %d red, want 85 (a third of 255)", x, got)
		}
	}
}

func TestAPictureCutFromALargerOneIsReadWhereItStarts(test *testing.T) {
	whole := flatPicture(8, 8, color.NRGBA{A: 255})
	part := whole.SubImage(image.Rect(4, 4, 8, 8)).(*image.NRGBA)
	for y := 4; y < 8; y++ {
		for x := 4; x < 8; x++ {
			whole.SetNRGBA(x, y, color.NRGBA{B: 255, A: 255})
		}
	}
	if got := Shrink(part, 2).NRGBAAt(0, 0); got != (color.NRGBA{B: 255, A: 255}) {
		test.Errorf("the corner cut out shrank to %v, want its own blue", got)
	}
}

func benchmarkShrink(b *testing.B, side, largest int) {
	picture := flatPicture(side, side, color.NRGBA{R: 200, A: 255})
	b.ResetTimer()
	for b.Loop() {
		Shrink(picture, largest)
	}
}

// The plan's numbers: 16k to 4k about 0.5 s on a whole factor, 1.5–2 s otherwise, 64 MB.
func BenchmarkShrink16kTo4kByAWholeFactor(b *testing.B) { benchmarkShrink(b, 16384, 4096) }
func BenchmarkShrink10kTo4kByAFraction(b *testing.B)    { benchmarkShrink(b, 10000, 4096) }
func BenchmarkShrink16kTo4095ByAFraction(b *testing.B)  { benchmarkShrink(b, 16384, 4095) }

// exactShrink is the area average worked out the slow way, in float64, pixel by pixel of the
// result: what Shrink's two paths must agree with.
func exactShrink(picture *image.NRGBA, targetWidth, targetHeight int) *image.NRGBA {
	width, height := picture.Rect.Dx(), picture.Rect.Dy()
	shrunk := image.NewNRGBA(image.Rect(0, 0, targetWidth, targetHeight))
	scaleX, scaleY := float64(width)/float64(targetWidth), float64(height)/float64(targetHeight)
	for row := range targetHeight {
		top, bottom := float64(row)*scaleY, float64(row+1)*scaleY
		for column := range targetWidth {
			left, right := float64(column)*scaleX, float64(column+1)*scaleX
			var sums [4]float64
			for y := int(top); y < height && float64(y) < bottom; y++ {
				coveredY := math.Min(bottom, float64(y+1)) - math.Max(top, float64(y))
				for x := int(left); x < width && float64(x) < right; x++ {
					coveredX := math.Min(right, float64(x+1)) - math.Max(left, float64(x))
					pixel := picture.NRGBAAt(x, y)
					weight := coveredX * coveredY * float64(pixel.A)
					sums[0] += weight * float64(pixel.R)
					sums[1] += weight * float64(pixel.G)
					sums[2] += weight * float64(pixel.B)
					sums[3] += weight
				}
			}
			bytes := shrunk.Pix[shrunk.PixOffset(column, row):]
			bytes[3] = byte(math.Min(sums[3]/(scaleX*scaleY)+0.5, 255))
			if sums[3] > 0 {
				for channel := range 3 {
					bytes[channel] = byte(sums[channel]/sums[3] + 0.5)
				}
			}
		}
	}
	return shrunk
}

// Shrink, by whole factors and by fractions, on thin pictures (1×N, N×1), to a side of 1 and at
// factors in the thousands, stays within one step of every byte of the exact average.
func TestShrinkAgreesWithTheExactAverageOnAnyShape(test *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	cases := []struct{ width, height, largest int }{{4096, 1, 1}, {1, 5000, 7}, {900, 600, 1}, {1000, 1000, 3}, {1000, 1000, 4}, {65536, 2, 16}}
	for range 300 {
		width, height := 1+random.IntN(200), 1+random.IntN(200)
		if longest := max(width, height); longest > 1 {
			cases = append(cases, struct{ width, height, largest int }{width, height, 1 + random.IntN(longest-1)})
		}
	}
	for _, size := range cases {
		picture := image.NewNRGBA(image.Rect(0, 0, size.width, size.height))
		for index := range picture.Pix {
			picture.Pix[index] = byte(random.IntN(256))
		}
		shrunk := Shrink(picture, size.largest)
		if shrunk.Rect.Dx() > size.largest || shrunk.Rect.Dy() > size.largest {
			test.Fatalf("%d×%d into %d gave %v", size.width, size.height, size.largest, shrunk.Rect.Size())
		}
		exact := exactShrink(picture, shrunk.Rect.Dx(), shrunk.Rect.Dy())
		for index := range shrunk.Pix {
			if exact.Pix[index|3] == 0 {
				continue // the colour of a pixel no one sees
			}
			if difference := int(shrunk.Pix[index]) - int(exact.Pix[index]); difference < -1 || difference > 1 {
				test.Fatalf("%d×%d into %d: byte %d is %d, the exact average %d",
					size.width, size.height, size.largest, index, shrunk.Pix[index], exact.Pix[index])
			}
		}
	}
}

// A cut-out picture (leaves, a fence) is painted past its edges in the colour of the edge, under
// zero opacity: the GPU's smooth sampling mixes a visible pixel with its transparent neighbour,
// and that neighbour's colour shows at the edge. Shrink gives every wholly transparent pixel black,
// so a shrunk cut-out gets a dark fringe the original did not have. stb_image_resize keeps that
// colour for the same reason (a tiny opacity in its alpha weighting).
func TestAWhollyTransparentAreaKeepsItsColourWhenShrunk(test *testing.T) {
	padded := color.NRGBA{G: 200, A: 0}
	for _, side := range []int{8, 6} { // the cheap path (8 into 4) and the general one (6 into 4)
		picture := flatPicture(side, side, padded)
		if got := Shrink(picture, 4).NRGBAAt(0, 0); got != padded {
			test.Errorf("%d into 4: a transparent green area shrank to %v, want %v", side, got, padded)
		}
	}
}

// A picture far wider than the device keeps its shape when shrunk: width × largest side is
// 2^31 for a 524,288-pixel strip on a 4,096 device, past a 32-bit int (GOARCH=386, Android on
// 32-bit ARM, TinyGo).
func TestAVeryWideStripShrinksToTheLargestSide(test *testing.T) {
	strip := image.NewNRGBA(image.Rect(0, 0, 1<<19, 1))
	shrunk := Shrink(strip, 4096)
	if shrunk.Rect.Dx() != 4096 || shrunk.Rect.Dy() != 1 {
		test.Errorf("the strip shrank to %d × %d, want 4096 × 1", shrunk.Rect.Dx(), shrunk.Rect.Dy())
	}
}
