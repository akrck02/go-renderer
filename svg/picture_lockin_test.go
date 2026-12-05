package svg

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// These lock in what an icon set relies on from Picture, before the package's insides change.

func pictureOf(test *testing.T, source string, side int) *draw2d.Image {
	test.Helper()
	drawing, err := Read([]byte(source))
	if err != nil {
		test.Fatal(err)
	}
	return drawing.Picture(side, side)
}

func alphaAt(picture *draw2d.Image, x, y int) uint8 { return picture.Pixels.NRGBAAt(x, y).A }

func TestAPictureIsAsLargeAsAsked(test *testing.T) {
	picture := pictureOf(test, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect width="24" height="24"/></svg>`, 48)
	if bounds := picture.Pixels.Bounds(); bounds.Dx() != 48 || bounds.Dy() != 48 {
		test.Fatalf("got %v", bounds)
	}
}

func TestHiddenShapesAreNotPainted(test *testing.T) {
	picture := pictureOf(test, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10">
		<rect width="10" height="10" display="none"/>
		<g visibility="hidden"><rect width="10" height="10"/></g></svg>`, 10)
	if alpha := alphaAt(picture, 5, 5); alpha != 0 {
		test.Fatalf("a hidden shape left alpha %d", alpha)
	}
}

func TestCurrentColourIsBlackForAnIconOnItsOwn(test *testing.T) {
	picture := pictureOf(test, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" fill="currentColor"/></svg>`, 10)
	if got := picture.Pixels.NRGBAAt(5, 5); got.R != 0 || got.G != 0 || got.B != 0 || got.A != 255 {
		test.Fatalf("got %v", got)
	}
}

func TestAnOutlineWithoutFillLeavesItsMiddleEmpty(test *testing.T) {
	// the Lucide way: fill none, a stroke of 2 in a 24 view box
	picture := pictureOf(test, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="black" stroke-width="2"><rect x="4" y="4" width="16" height="16"/></svg>`, 48)
	if alphaAt(picture, 24, 24) != 0 {
		test.Fatal("the middle of an outline is painted")
	}
	if alphaAt(picture, 8, 24) != 255 { // the stroke at x = 4 in the view box spans 3–5, pixels 6–10
		test.Fatalf("the stroke, scaled with the view box, leaves alpha %d where it lies", alphaAt(picture, 8, 24))
	}
}
