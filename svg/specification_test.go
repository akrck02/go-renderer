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
// as one of eight is #rrggbbaa: a square filled "#f008" is red, half seen. ParseHex reads 3, 6
// and 8 digits but not 4, so the fill is not read and the square is painted in the black every
// shape starts with.
func TestAColourOfFourDigitsIsReadAsRedGreenBlueAndOpacity(test *testing.T) {
	test.Skip("hunter: fill=\"#f008\" is not read (ParseHex takes 3, 6 or 8 digits), so the shape is painted opaque black (severity 2, pre-existing)")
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
// the background many exported icons start with. Lengths are read as plain numbers, so "100%" is
// not one, the width is 0 and nothing is drawn; a circle at cx="50%" is drawn at the corner.
func TestALengthInPercentIsAShareOfTheViewBox(test *testing.T) {
	test.Skip("hunter: lengths in percent are not read: a rect of width and height 100% draws nothing (severity 2, pre-existing)")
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
// of the element"). It is read as no view box at all, and the document's width and height are
// used instead, so the shapes are drawn.
func TestAViewBoxOfNoWidthDrawsNothing(test *testing.T) {
	test.Skip("hunter: viewBox=\"0 0 0 16\" falls back to width and height and draws the shapes, where SVG draws nothing (severity 1, pre-existing)")
	source := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 0 16" width="16" height="16"><rect width="16" height="16"/></svg>`
	if area, _ := coveredArea(test, source, 16); area != 0 {
		test.Errorf("a drawing with a view box of no width covers %.1f pixels", area)
	}
}

// A stroke is drawn where the transform takes it, its width with it: a line stretched four times
// across by scale(4, 1) is four times as wide, and a skew, which keeps areas, keeps the stroke's.
// The width is multiplied by the transform's mean scale instead, and the outline is stroked after
// it is placed, so the stretched line is half as wide as it should be and the skewed one wider.
func TestAStrokeIsStretchedAndSkewedWithItsShape(test *testing.T) {
	test.Skip("hunter: strokes take the transform's mean scale: under scale(4,1) a 1-unit line covers 32 units where 64 are due, under skewX(30) a 2-unit one 36.4 where 32 are (severity 2, pre-existing)")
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
// (the dots of a "more" icon), drawn 24 pixels a side, covers π pixels. Curves are cut into pieces
// a pixel long, so a dot a pixel or two across is drawn as a hexagon or a diamond: 10% light at
// 16 and 24 pixels, and a whole circle drawn in one pixel covers half of it, not π/4.
func TestASmallDotCoversItsArea(test *testing.T) {
	test.Skip("hunter: curves cut into 1-pixel pieces leave small dots 10% light (radius 1 px: 2.82 of 3.14) and a circle in one pixel at 0.50 of 0.785 (severity 2, pre-existing)")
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
