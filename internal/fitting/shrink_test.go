package fitting

import (
	"image"
	"image/color"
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

func TestAPictureThatFitsIsReturnedAsItIs(t *testing.T) {
	picture := flatPicture(8, 4, color.NRGBA{R: 10, A: 255})
	if Shrink(picture, 8) != picture {
		t.Error("a picture within the largest side was copied")
	}
}

func TestAShrunkPictureKeepsItsShapeWithinTheLargestSide(t *testing.T) {
	shrunk := Shrink(flatPicture(16, 8, color.NRGBA{A: 255}), 4)
	if shrunk.Rect.Dx() != 4 || shrunk.Rect.Dy() != 2 {
		t.Errorf("16×8 into 4 gave %v, want 4×2", shrunk.Rect.Size())
	}
}

func TestAFlatColourStaysFlatAtAnyFactor(t *testing.T) {
	shade := color.NRGBA{R: 200, G: 100, B: 50, A: 180}
	sizes := []struct{ side, largest int }{{16, 4}, {10, 4}, {1000, 3}, {7, 6}}
	for _, size := range sizes {
		shrunk := Shrink(flatPicture(size.side, size.side, shade), size.largest)
		for y := range shrunk.Rect.Dy() {
			for x := range shrunk.Rect.Dx() {
				if got := shrunk.NRGBAAt(x, y); got != shade {
					t.Fatalf("%d into %d: pixel %d,%d is %v, want %v", size.side, size.largest, x, y, got, shade)
				}
			}
		}
	}
}

func TestATransparentPixelLendsNoColour(t *testing.T) {
	picture := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	picture.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	picture.SetNRGBA(1, 0, color.NRGBA{G: 255, A: 0}) // green nobody sees
	got := Shrink(picture, 1).NRGBAAt(0, 0)
	if want := (color.NRGBA{R: 255, A: 128}); got != want {
		t.Errorf("red beside a transparent pixel averaged to %v, want %v", got, want)
	}
}

// A whole factor takes the cheap path; it must give what the general one gives.
func TestTheCheapPathAveragesAsTheGeneralOneDoes(t *testing.T) {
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
			t.Fatalf("byte %d: cheap path %d, general %d", index, cheap.Pix[index], general.Pix[index])
		}
	}
}

func TestAPixelSplitBetweenTwoNewPixelsCountsInBothByItsShare(t *testing.T) {
	picture := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	for x, shade := range []byte{0, 255, 0} {
		picture.SetNRGBA(x, 0, color.NRGBA{R: shade, A: 255})
	}
	shrunk := Shrink(picture, 2) // the middle pixel falls half in each new one
	for x := range 2 {
		if got := shrunk.NRGBAAt(x, 0).R; got != 85 {
			t.Errorf("new pixel %d is %d red, want 85 (a third of 255)", x, got)
		}
	}
}

func TestAPictureCutFromALargerOneIsReadWhereItStarts(t *testing.T) {
	whole := flatPicture(8, 8, color.NRGBA{A: 255})
	part := whole.SubImage(image.Rect(4, 4, 8, 8)).(*image.NRGBA)
	for y := 4; y < 8; y++ {
		for x := 4; x < 8; x++ {
			whole.SetNRGBA(x, y, color.NRGBA{B: 255, A: 255})
		}
	}
	if got := Shrink(part, 2).NRGBAAt(0, 0); got != (color.NRGBA{B: 255, A: 255}) {
		t.Errorf("the corner cut out shrank to %v, want its own blue", got)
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
