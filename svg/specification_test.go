package svg

import (
	"math"
	"testing"
)

// Hunter q, round 63: what the SVG specification says of colours, lengths, view boxes and
// strokes, against what is drawn.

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

// sixteenUnits is a document 16 units a side holding body.
func sixteenUnits(body string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16">` + body + `</svg>`
}

// A colour of four hex digits is #rgba, as CSS Color 4 (which SVG 2 takes its colours from) says,
// as one of eight is #rrggbbaa: a square filled "#f008" is red, half seen, not the black every
// shape starts with when its fill cannot be read.
func TestAColourOfFourDigitsIsReadAsRedGreenBlueAndOpacity(test *testing.T) {
	_, middle := coveredArea(test, sixteenUnits(`<rect width="16" height="16" fill="#f008"/>`), 16)
	if middle != [4]uint8{255, 0, 0, 136} {
		test.Errorf("#f008 paints %v; want red at 136 of 255, as #ff000088 does", middle)
	}
}

// Colours of three, six and eight digits read as SVG writes them: the lock-in beside the fault.
func TestColoursOfThreeSixAndEightDigitsAreRead(test *testing.T) {
	for fill, want := range map[string][4]uint8{"#f00": {255, 0, 0, 255}, "#ff0000": {255, 0, 0, 255}, "#ff000088": {255, 0, 0, 136}} {
		if _, middle := coveredArea(test, sixteenUnits(`<rect width="16" height="16" fill="`+fill+`"/>`), 16); middle != want {
			test.Errorf("%s paints %v; want %v", fill, middle, want)
		}
	}
}

// A length in percent is a share of the view box: a rectangle 100% wide and high covers it all,
// the background many exported icons start with, rather than a width of 0 that draws nothing.
func TestALengthInPercentIsAShareOfTheViewBox(test *testing.T) {
	if area, _ := coveredArea(test, sixteenUnits(`<rect width="100%" height="100%" fill="#f00"/>`), 16); area < 255 {
		test.Errorf("a rectangle 100%% a side covers %.1f of 256 pixels", area)
	}
}

// Numbers are read as SVG writes them: -0 is 0, .5e-3 is a number, and one past what a float
// holds (1e309) is not a length, so the rectangle it sizes is not drawn rather than drawn forever.
func TestNumbersAreReadAsSVGWritesThem(test *testing.T) {
	area, _ := coveredArea(test, sixteenUnits(`<rect x="-0" y=".5e-3" width="16" height="15.9995" fill="#f00"/>`), 16)
	if math.Abs(area-256) > 0.01 {
		test.Errorf("a rectangle at -0, .5e-3 covers %.3f pixels; want 256", area)
	}
	if area, _ := coveredArea(test, sixteenUnits(`<rect width="16" height="1e309"/>`), 16); area != 0 {
		test.Errorf("a rectangle 1e309 high covers %.1f pixels; want none", area)
	}
}

// A view box of no width turns the drawing off, as SVG says ("a value of zero disables rendering
// of the element"), rather than being dropped for the document's width and height.
func TestAViewBoxOfNoWidthDrawsNothing(test *testing.T) {
	source := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 0 16" width="16" height="16"><rect width="16" height="16"/></svg>`
	if area, _ := coveredArea(test, source, 16); area != 0 {
		test.Errorf("a drawing with a view box of no width covers %.1f pixels", area)
	}
}

// A stroke is drawn where the transform takes it, its width with it: a line stretched four times
// across by scale(4, 1) is four times as wide, and a skew, which keeps areas, keeps the stroke's.
// So the outline is stroked in the shape's own units and then placed, rather than stroked with a
// width scaled by one number, which leaves the stretched line half as wide and the skewed one wider.
func TestAStrokeIsStretchedAndSkewedWithItsShape(test *testing.T) {
	const pixelsPerUnit = 10
	for _, line := range []struct {
		name, body string
		want       float64
	}{
		{"stretched", `<path d="M2 0 V16" stroke="#000" stroke-width="1" fill="none" transform="scale(4,1)"/>`, 64},
		{"skewed", `<path d="M4 0 V16" stroke="#000" stroke-width="2" fill="none" transform="skewX(30)"/>`, 32},
	} {
		area, _ := coveredArea(test, sixteenUnits(line.body), 16*pixelsPerUnit)
		if got := area / (pixelsPerUnit * pixelsPerUnit); math.Abs(got-line.want) > 0.05*line.want {
			test.Errorf("the %s line covers %.1f square units; want %.0f", line.name, got, line.want)
		}
	}
}

// A round dot covers its area at the sizes icons are drawn at: a dot of radius 1 in a 24-unit icon
// (the dots of a "more" icon), drawn 24 pixels a side, covers π pixels. Curves cut into pieces a
// pixel long draw such a dot as a hexagon or a diamond, 10% light, so they are cut by how far a
// piece may stray from the curve in pixels instead, and a circle drawn in one pixel covers π/4.
func TestASmallDotCoversItsArea(test *testing.T) {
	dot := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="1"/></svg>`
	if area, _ := coveredArea(test, dot, 24); math.Abs(area-math.Pi) > 0.03*math.Pi {
		test.Errorf("a dot of radius 1 pixel covers %.3f pixels; want π", area)
	}
	whole := sixteenUnits(`<circle cx="8" cy="8" r="8"/>`)
	if area, _ := coveredArea(test, whole, 1); math.Abs(area-math.Pi/4) > 0.03 {
		test.Errorf("a circle drawn in one pixel covers %.3f of it; want π/4", area)
	}
}

// A large circle covers its area: π/4 of a picture 4,096 pixels a side, the lock-in beside the
// small dot.
func TestALargeCircleCoversItsArea(test *testing.T) {
	const side = 4096
	area, _ := coveredArea(test, sixteenUnits(`<circle cx="8" cy="8" r="8"/>`), side)
	if share := area / (side * side); math.Abs(share-math.Pi/4) > 0.001 {
		test.Errorf("a circle 4,096 pixels across covers %.5f of its square; want π/4", share)
	}
}

// A self-crossing star is filled as each rule says: its middle is inside under non-zero, which
// counts how the edges wind, and outside under even-odd, which counts how many were crossed.
func TestASelfCrossingStarIsFilledAsEachRuleSays(test *testing.T) {
	star := `<path d="M8 1 L12 15 L1 6 H15 L4 15 Z"`
	if _, middle := coveredArea(test, sixteenUnits(star+`/>`), 160); middle[3] != 255 {
		test.Errorf("under non-zero the star's middle shows %v", middle)
	}
	if _, middle := coveredArea(test, sixteenUnits(star+` fill-rule="evenodd"/>`), 160); middle[3] != 0 {
		test.Errorf("under even-odd the star's middle shows %v", middle)
	}
}

// A closed path whose last point is its first is stroked as the same path without that point:
// the close adds an edge of no length, which must not make a corner of its own.
func TestAClosedPathEndingWhereItBeganIsStrokedAsOneWithout(test *testing.T) {
	plain, _ := coveredArea(test, sixteenUnits(`<path d="M4 4 H12 V12 H4 Z" stroke="#000" stroke-width="2" fill="none"/>`), 160)
	repeated, _ := coveredArea(test, sixteenUnits(`<path d="M4 4 H12 V12 H4 V4 Z" stroke="#000" stroke-width="2" fill="none"/>`), 160)
	if math.Abs(plain-repeated) > 1 {
		test.Errorf("with its first point repeated the square's stroke covers %.1f pixels; without, %.1f", repeated, plain)
	}
}

// A sharp corner is drawn with its miter's point only under a miter limit that allows it: at
// SVG's default of 4 a corner this sharp is cut (bevelled), and at 100 its spike is drawn.
func TestASharpCornersSpikeFollowsTheMiterLimit(test *testing.T) {
	corner := `<path d="M7.5 2 L8 10 L8.5 2" stroke="#000" stroke-width="0.5" fill="none"`
	cut, _ := coveredArea(test, sixteenUnits(corner+`/>`), 160)
	spiked, _ := coveredArea(test, sixteenUnits(corner+` stroke-miterlimit="100"/>`), 160)
	if !(spiked > cut+50) {
		test.Errorf("the corner covers %.1f pixels with a miter limit of 100 and %.1f with 4; want the spike to add", spiked, cut)
	}
}

// Hunter q, round 66: an svg inside an svg (after 0ba6faa).

// An svg inside another is a viewport of its own: its view box is fitted into its width and
// height, and one of no size draws nothing, as the root's does since 0ba6faa. The inner svg is
// read as a plain group instead, so its view box is left out: a square 160 units a side in an
// inner svg 8 units wide, which should cover a quarter of a 16-unit icon, covers all of it, and an
// inner svg with a view box of no width still draws.
func TestAnSVGInsideAnSVGFitsItsViewBox(test *testing.T) {
	test.Skip("hunter: a nested svg's viewBox, width and height are not read: viewBox 0 0 160 160 at 8 × 8 draws its 160-unit square over the whole 16-unit icon, and viewBox 0 0 0 16 still draws (severity 2, pre-existing)")
	scaled := sixteenUnits(`<svg viewBox="0 0 160 160" width="8" height="8"><rect width="160" height="160"/></svg>`)
	if area, _ := coveredArea(test, scaled, 16); math.Abs(area-64) > 1 {
		test.Errorf("an inner svg 8 units a side covers %.1f pixels of 256; want 64", area)
	}
	empty := sixteenUnits(`<svg viewBox="0 0 0 16" width="16" height="16"><rect width="16" height="16"/></svg>`)
	if area, _ := coveredArea(test, empty, 16); area != 0 {
		test.Errorf("an inner svg with a view box of no width covers %.1f pixels", area)
	}
}

// Percent lengths on a view box that is not square are shares of its width, its height, or its
// diagonal over √2 for a radius or a stroke's width, as SVG says; a use of a shape with them,
// placed in percent too, is drawn alike.
func TestPercentLengthsOnAWideViewBoxAreSharesOfItsSides(test *testing.T) {
	wide := func(body string) string {
		return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100">` + body + `</svg>`
	}
	diagonal := math.Hypot(200, 100) / math.Sqrt2
	for _, shape := range []struct {
		name, body string
		want       float64
	}{
		{"a circle of r 20%", `<circle cx="100" cy="50" r="20%"/>`, math.Pi * 0.2 * diagonal * 0.2 * diagonal},
		{"a used circle of r 10% at 50%", `<defs><circle id="dot" r="10%"/></defs><use href="#dot" x="50%" y="50%"/>`, math.Pi * 0.1 * diagonal * 0.1 * diagonal},
		{"a line 5% wide", `<path d="M10 50 H190" stroke="#000" stroke-width="5%" fill="none"/>`, 180 * 0.05 * diagonal},
	} {
		if area, _ := coveredArea(test, wide(shape.body), 200); math.Abs(area-shape.want) > 0.01*shape.want {
			test.Errorf("%s covers %.1f pixels; want %.1f", shape.name, area, shape.want)
		}
	}
}

// A stroke with round caps under scale(4, 1) is stretched with its shape, caps and all: a line 12
// units long and 1 wide becomes 4 × (12 + π/4) square units.
func TestARoundCappedStrokeIsStretchedWithItsShape(test *testing.T) {
	const pixelsPerUnit = 10
	body := `<path d="M2 2 V14" stroke="#000" stroke-width="1" stroke-linecap="round" fill="none" transform="scale(4,1)"/>`
	area, _ := coveredArea(test, sixteenUnits(body), 16*pixelsPerUnit)
	if got, want := area/(pixelsPerUnit*pixelsPerUnit), 4*(12+math.Pi/4); math.Abs(got-want) > 0.01*want {
		test.Errorf("the stretched line covers %.2f square units; want %.2f", got, want)
	}
}
