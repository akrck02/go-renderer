package overlay

import (
	"bytes"
	"image"
	"image/draw"
	"testing"
)

// copyAlpha gives the bytes image/draw gives, for a source that starts away from its origin, an
// area that runs past either picture's edge and an area that does not reach them: it replaced
// image/draw only to be faster.
func TestCopyingAlphaGivesTheBytesImageDrawGives(test *testing.T) {
	from := image.NewAlpha(image.Rect(3, 5, 23, 17))
	for index := range from.Pix {
		from.Pix[index] = byte(index*37 + 11)
	}
	cases := []struct {
		name    string
		area    image.Rectangle
		fromMin image.Point
	}{
		{"whole", image.Rect(4, 2, 24, 14), image.Pt(3, 5)},
		{"inside", image.Rect(10, 10, 15, 12), image.Pt(8, 9)},
		{"past the source", image.Rect(0, 0, 30, 30), image.Pt(10, 10)},
		{"past the destination", image.Rect(25, 25, 50, 50), image.Pt(3, 5)},
		{"before the source", image.Rect(0, 0, 10, 10), image.Pt(0, 0)},
	}
	for _, sample := range cases {
		want := image.NewAlpha(image.Rect(0, 0, 32, 32))
		got := image.NewAlpha(image.Rect(0, 0, 32, 32))
		for index := range want.Pix {
			want.Pix[index], got.Pix[index] = 200, 200
		}
		draw.Draw(want, sample.area, from, sample.fromMin, draw.Src)
		copyAlpha(got, sample.area, from, sample.fromMin)
		if !bytes.Equal(want.Pix, got.Pix) {
			test.Errorf("copying %s differs from image/draw", sample.name)
		}
	}
}
