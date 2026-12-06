package svg

import (
	"math"
	"testing"
)

// Hunter q, round 81: SVG's numbers and percents after 2daa7a1, which reads lengths as decimals
// only and stroke percents where a shape is drawn.

// hundredUnits wraps a body in a root whose view box is 100 units a side, so its diagonal over √2
// is 100 and a stroke's percent is that many units.
func hundredUnits(body string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100">` + body + `</svg>`
}

// Every way SVG writes a number is read, as a stroke's width, in percent too: a leading or trailing
// point, a sign, an exponent in either case, and minus zero.
func TestEveryFormOfASVGNumberIsALength(test *testing.T) {
	for written, want := range map[string]float64{
		".5": 0.5, "5.": 5, "+5": 5, "1e3": 1000, "1E-2": 0.01, "-0": 0, "+.5": 0.5, "5px": 5,
		"1E-2%": 0.01, "1e1%": 10, ".5%": 0.5,
	} {
		drawn := mustRead(test, hundredUnits(`<path d="M0 0 H10" stroke="#000" stroke-width="`+written+`"/>`)).shapes[0]
		if drawn.strokeWidth != want {
			test.Errorf("stroke-width %q reads as %v, want %v", written, drawn.strokeWidth, want)
		}
	}
}

// What is not a number keeps the width before it, the initial 1: an exponent or a sign alone, two
// points, a sign in the middle.
func TestWhatIsNotASVGNumberIsNoLength(test *testing.T) {
	for _, written := range []string{"1e", "e1", ".", "+", "1..2", "1e2.5", "--1", "1+2", "1e999", "0x1p4"} {
		drawn := mustRead(test, hundredUnits(`<path d="M0 0 H10" stroke="#000" stroke-width="`+written+`"/>`)).shapes[0]
		if drawn.strokeWidth != 1 {
			test.Errorf("stroke-width %q reads as %v, want the initial 1", written, drawn.strokeWidth)
		}
	}
}

// Stroke percents on the root's own shapes are shares of the root's view box; a use inside an
// inner svg draws its shape in the inner svg's viewport, its radius, place and stroke in percent
// shares of the inner view box.
func TestStrokePercentsOnTheRootAndAUseInsideAnInnerSVG(test *testing.T) {
	root := mustRead(test, hundredUnits(`<path d="M0 0 H10" stroke="#000" stroke-width="10%" `+
		`stroke-dasharray="5%, 2" stroke-dashoffset="1%"/>`)).shapes[0]
	if root.strokeWidth != 10 || len(root.dashes) != 2 || root.dashes[0] != 5 || root.dashes[1] != 2 || root.dashOffset != 1 {
		test.Errorf("on the root: width %v, dashes %v, offset %v; want 10, [5 2], 1", root.strokeWidth, root.dashes, root.dashOffset)
	}
	used := mustRead(test, hundredUnits(`<defs><circle id="dot" r="10%" stroke="#000" stroke-width="10%"/></defs>`+
		`<svg width="100" height="100" viewBox="0 0 10 10"><use href="#dot" x="50%" y="50%"/></svg>`)).shapes[0]
	if left := placedEnd(used, 0); !near(left, point{40, 50}) || math.Abs(used.strokeWidth-1) > 1e-9 {
		test.Errorf("the use inside the inner svg starts at %v with a stroke %v; want (40,50) and 1 inner unit", left, used.strokeWidth)
	}
}

// Opacities may be written in percent (SVG 2 takes them from CSS Color 4, an <alpha-value> is a
// number or a percentage): a square of opacity 50% is half seen, as one of 0.5 is. Opacities are
// read as numbers alone, so 50% is taken as no opacity and the square is drawn whole.
func TestAnOpacityInPercentIsAShare(test *testing.T) {
	for _, name := range []string{"opacity", "fill-opacity", "stroke-opacity"} {
		drawn := mustRead(test, hundredUnits(`<rect width="10" height="10" stroke="#000" `+name+`="50%"/>`)).shapes[0]
		if read := map[string]float64{"opacity": drawn.opacity, "fill-opacity": drawn.fillOpacity, "stroke-opacity": drawn.strokeOpacity}[name]; read != 0.5 {
			test.Errorf("%s 50%% reads as %v, want 0.5", name, read)
		}
	}
}

// A stroke's width may not be negative: SVG refuses -.5e+1 and -10%, and the stroke keeps the
// width before it, the initial 1; a stop's opacity, a CSS alpha value too, may be a percentage.
func TestANegativeStrokeWidthIsRefusedAndAStopOpacityMayBeAPercentage(test *testing.T) {
	for _, written := range []string{"-.5e+1", "-10%"} {
		drawn := mustRead(test, hundredUnits(`<path d="M0 0 H10" stroke="#000" stroke-width="`+written+`"/>`)).shapes[0]
		if drawn.strokeWidth != 1 {
			test.Errorf("stroke-width %q reads as %v, want the initial 1", written, drawn.strokeWidth)
		}
	}
	faded := mustRead(test, hundredUnits(`<linearGradient id="fade"><stop stop-color="#000" stop-opacity="50%"/></linearGradient>`+
		`<rect width="10" height="10" fill="url(#fade)"/>`)).shapes[0]
	if faded.fill.colour[3] != 0.5 {
		test.Errorf("a stop of opacity 50%% paints an alpha of %v, want 0.5", faded.fill.colour[3])
	}
}
