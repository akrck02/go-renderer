package svg

import (
	"fmt"
	"math"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// opacityAt is how covered a pixel of a drawing's picture is, from 0 to 1.
func opacityAt(test *testing.T, source string, width, height, x, y int) float64 {
	test.Helper()
	picture := mustRead(test, source).Picture(width, height)
	return float64(picture.Pixels.NRGBAAt(x, y).A) / 255
}

func pictureOf(test *testing.T, source string, side int) *draw2d.Image {
	test.Helper()
	drawing, err := Read([]byte(source))
	if err != nil {
		test.Fatal(err)
	}
	return drawing.Picture(side, side)
}

func alphaAt(picture *draw2d.Image, x, y int) uint8 { return picture.Pixels.NRGBAAt(x, y).A }

// coveredArea is how many pixels a document's picture of side × side covers, its opacities added
// up, and the colour at its middle.
func coveredArea(test *testing.T, source string, side int) (float64, [4]uint8) {
	test.Helper()
	picture := pictureOf(test, source, side).Pixels
	total := 0.0
	for index := 3; index < len(picture.Pix); index += 4 {
		total += float64(picture.Pix[index]) / 255
	}
	middle := picture.NRGBAAt(side/2, side/2)
	return total, [4]uint8{middle.R, middle.G, middle.B, middle.A}
}

// tenUnits is a document of 10 units a side, drawn at a pixel a unit in a picture of 10.
func tenUnits(inside string) string {
	return `<svg viewBox="0 0 10 10">` + inside + `</svg>`
}

// sixteenUnits is a document 16 units a side holding body.
func sixteenUnits(body string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16">` + body + `</svg>`
}

func TestAPictureIsAsLargeAsAsked(test *testing.T) {
	picture := pictureOf(test, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect width="24" height="24"/></svg>`, 48)
	if bounds := picture.Pixels.Bounds(); bounds.Dx() != 48 || bounds.Dy() != 48 {
		test.Fatalf("got %v", bounds)
	}
}

// A size worked out by a layout (an icon's box less its padding, in a window made very small) can
// come out negative. Picture then gives a picture, as draw2d.NewBlankImage takes the same size,
// instead of stopping the program.
func TestAPictureOfANegativeSideIsEmpty(test *testing.T) {
	drawing, err := Read([]byte(`<svg viewBox="0 0 10 10"><rect width="10" height="10" fill="red"/></svg>`))
	if err != nil {
		test.Fatal(err)
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Fatalf("Picture(-1, 10) panicked: %v", recovered)
		}
	}()
	drawing.Picture(-1, 10)
}

// The view box fills the picture as SVG's default says: scaled to fit, its middle in the middle.
func TestTheViewBoxIsScaledToFitAndCentred(test *testing.T) {
	quarter := `<svg viewBox="0 0 24 24"><rect width="12" height="12"/></svg>`
	if opacityAt(test, quarter, 48, 48, 23, 23) < 0.99 || opacityAt(test, quarter, 48, 48, 24, 24) > 0.01 {
		test.Error("a quarter of the view box does not cover a quarter of a picture twice its size")
	}
	whole := `<svg viewBox="0 0 10 10"><rect width="10" height="10"/></svg>`
	if opacityAt(test, whole, 40, 20, 5, 10) > 0.01 || opacityAt(test, whole, 40, 20, 20, 10) < 0.99 {
		test.Error("a square drawing in a wide picture is not drawn in its middle")
	}
}

// Shapes are painted in order, each over the ones before, in their own colours.
func TestShapesArePaintedInOrderInTheirColours(test *testing.T) {
	source := `<svg viewBox="0 0 2 2"><rect width="2" height="2" fill="#ff0000"/>` +
		`<rect width="1" height="2" fill="#0000ff" fill-opacity="0.5"/></svg>`
	picture := mustRead(test, source).Picture(2, 2)
	red, mixed := picture.Pixels.NRGBAAt(1, 0), picture.Pixels.NRGBAAt(0, 0)
	if red.R != 255 || red.B != 0 || red.A != 255 {
		test.Errorf("the red square alone is %v", red)
	}
	if mixed.A != 255 || math.Abs(float64(mixed.R)-127.5) > 2 || math.Abs(float64(mixed.B)-127.5) > 2 {
		test.Errorf("half blue over red is %v, want an even mix", mixed)
	}
}

// strokedIcon is an icon drawn as most sets draw them, 24 units a side, stroked 2 wide with round
// caps and joins: a circle, an arc, a rounded square and a few lines.
const strokedIcon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="black"
 stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
 <circle cx="12" cy="12" r="10"/><path d="M8 14s1.5 2 4 2 4-2 4-2"/><rect x="7" y="7" width="3" height="3" rx="1"/>
 <path d="M15 8h2M9 18l6-12"/><circle cx="16" cy="9" r="1"/></svg>`

// filledIcon is the same icon filled: discs and a crescent.
const filledIcon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">
 <path d="M12 2a10 10 0 1 0 0 20a10 10 0 1 0 0-20zm0 2a8 8 0 1 1 0 16a8 8 0 1 1 0-16z"/>
 <circle cx="9" cy="10" r="1.5"/><circle cx="15" cy="10" r="1.5"/><path d="M7 14c2 4 8 4 10 0z"/></svg>`

// BenchmarkDrawingAnIcon draws each icon at the sizes an interface shows them.
func BenchmarkDrawingAnIcon(benchmark *testing.B) {
	for _, icon := range []struct{ name, source string }{{"stroked", strokedIcon}, {"filled", filledIcon}} {
		drawing, err := Read([]byte(icon.source))
		if err != nil {
			benchmark.Fatal(err)
		}
		for _, side := range []int{24, 48, 96} {
			benchmark.Run(fmt.Sprintf("%s/%d", icon.name, side), func(benchmark *testing.B) {
				for benchmark.Loop() {
					drawing.Picture(side, side)
				}
			})
		}
	}
}
