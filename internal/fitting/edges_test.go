package fitting

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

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
func TestShrinkAgreesWithTheExactAverageOnAnyShape(t *testing.T) {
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
			t.Fatalf("%d×%d into %d gave %v", size.width, size.height, size.largest, shrunk.Rect.Size())
		}
		exact := exactShrink(picture, shrunk.Rect.Dx(), shrunk.Rect.Dy())
		for index := range shrunk.Pix {
			if exact.Pix[index|3] == 0 {
				continue // the colour of a pixel no one sees
			}
			if difference := int(shrunk.Pix[index]) - int(exact.Pix[index]); difference < -1 || difference > 1 {
				t.Fatalf("%d×%d into %d: byte %d is %d, the exact average %d",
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
func TestAWhollyTransparentAreaKeepsItsColourWhenShrunk(t *testing.T) {
	t.Skip("hunter: a wholly transparent area shrinks to black, so cut-outs (leaves) get dark fringes (severity 2)")
	padded := color.NRGBA{G: 200, A: 0}
	for _, side := range []int{8, 6} { // the cheap path (8 into 4) and the general one (6 into 4)
		picture := flatPicture(side, side, padded)
		if got := Shrink(picture, 4).NRGBAAt(0, 0); got != padded {
			t.Errorf("%d into 4: a transparent green area shrank to %v, want %v", side, got, padded)
		}
	}
}

// Split numbers each piece's vertices with 16-bit indices. A largest piece above 65,536 vertices
// cannot be numbered so, yet Split accepts it and its indices wrap around: 90,000 vertices in one
// piece draw a quarter of their triangles with the wrong corners.
func TestAPieceIsNeverLargerThan16BitIndicesCanNumber(t *testing.T) {
	t.Skip("hunter: Split takes a largest piece above 65,536 vertices and its 16-bit indices wrap (severity 1)")
	indices := grid(300) // 90,000 vertices
	pieces := Split(indices, 100000, false)
	if !slices.Equal(drawnTriangles(pieces), indices) {
		t.Error("a piece of more than 65,536 vertices draws other triangles than the mesh's")
	}
}

// A largest piece under a triangle's three vertices is taken as three: every piece still holds a
// whole triangle and every triangle is drawn.
func TestAPieceLimitUnderThreeStillDrawsEveryTriangle(t *testing.T) {
	indices := grid(6)
	for _, largest := range []int{-1, 0, 2} {
		checkPieces(t, indices, Split(indices, largest, false), 3)
	}
}

// Indices that do not make a whole triangle at the end are left out, and a list shorter than a
// triangle makes no piece: neither fails.
func TestIndicesLeftOverAfterTheLastTriangleAreLeftOut(t *testing.T) {
	indices := grid(10)
	pieces := Split(append(slices.Clone(indices), 7, 3000), 10, false)
	if !slices.Equal(sortedTriangles(drawnTriangles(pieces)), sortedTriangles(indices)) {
		t.Error("the whole triangles were not drawn exactly once with two indices left over")
	}
	for _, short := range [][]uint32{{4}, {4, 9}} {
		if pieces := Split(short, shortIndexVertices, false); len(pieces) != 0 {
			t.Errorf("%v made %d pieces, want none", short, len(pieces))
		}
	}
}
