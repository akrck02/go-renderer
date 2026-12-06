package svg

import (
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// Hunter q, round 79: lengths in percent in every place SVG allows them, after 5a8d72a.

// wideBox wraps a body in a root whose view box is twice as wide as high, so that a share of the
// width, of the height and of the diagonal over √2 are three different numbers.
func wideBox(body string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100">` + body + `</svg>`
}

// shareOf writes percent of a side as SVG would have it written in user units.
func shareOf(percent, side float64) string {
	return strconv.FormatFloat(percent/100*side, 'g', -1, 64)
}

// sameShapes says whether two documents read as the same shapes, placed and painted alike.
func sameShapes(test *testing.T, one, other string) bool {
	test.Helper()
	return reflect.DeepEqual(mustRead(test, one).shapes, mustRead(test, other).shapes)
}

// Each length that may be written in percent reads as the share SVG names for it: x, cx, x1, x2,
// width and rx of the view box's width; y, cy, y1, y2, height and ry of its height; r,
// stroke-width, stroke-dashoffset and each of stroke-dasharray of its diagonal over √2. 5a8d72a
// removed the test that told the width from the height for a line's ends; this tells them apart
// for every name.
func TestEveryLengthInPercentIsAShareOfTheSideSVGNames(test *testing.T) {
	width, height, diagonal := 200.0, 100.0, math.Hypot(200, 100)/math.Sqrt2
	stroke := `stroke="#000" fill="none" `
	for _, example := range []struct{ percent, numbers string }{
		{`<rect x="10%" y="10%" width="30%" height="30%" rx="5%" ry="5%"/>`,
			`<rect x="` + shareOf(10, width) + `" y="` + shareOf(10, height) + `" width="` + shareOf(30, width) +
				`" height="` + shareOf(30, height) + `" rx="` + shareOf(5, width) + `" ry="` + shareOf(5, height) + `"/>`},
		{`<line ` + stroke + `x1="10%" y1="20%" x2="90%" y2="80%"/>`,
			`<line ` + stroke + `x1="` + shareOf(10, width) + `" y1="` + shareOf(20, height) + `" x2="` + shareOf(90, width) +
				`" y2="` + shareOf(80, height) + `"/>`},
		{`<ellipse cx="50%" cy="50%" rx="20%" ry="20%"/>`,
			`<ellipse cx="` + shareOf(50, width) + `" cy="` + shareOf(50, height) + `" rx="` + shareOf(20, width) +
				`" ry="` + shareOf(20, height) + `"/>`},
		{`<circle cx="50" cy="50" r="10%"/>`, `<circle cx="50" cy="50" r="` + shareOf(10, diagonal) + `"/>`},
		{`<path d="M0 50 H200" ` + stroke + `stroke-width="3%" stroke-dasharray="10%, 5%" stroke-dashoffset="2%"/>`,
			`<path d="M0 50 H200" ` + stroke + `stroke-width="` + shareOf(3, diagonal) + `" stroke-dasharray="` +
				shareOf(10, diagonal) + ` ` + shareOf(5, diagonal) + `" stroke-dashoffset="` + shareOf(2, diagonal) + `"/>`},
		{`<svg x="10%" y="20%" width="50%" height="50%"><rect width="100%" height="100%"/></svg>`,
			`<svg x="` + shareOf(10, width) + `" y="` + shareOf(20, height) + `" width="` + shareOf(50, width) + `" height="` +
				shareOf(50, height) + `"><rect width="` + shareOf(50, width) + `" height="` + shareOf(50, height) + `"/></svg>`},
	} {
		if !sameShapes(test, wideBox(example.percent), wideBox(example.numbers)) {
			test.Errorf("%s does not read as %s", example.percent, example.numbers)
		}
	}
}

// A stroke's width in percent is a share of the viewport of the shape it strokes, not of the
// element it was written on: the property inherits as a percentage (CSS computes stroke-width as
// "an absolute length or percentage"). Written on a group, or on an inner svg, around an inner svg
// whose view box is 10 units wide, 10% is 1 of its units, drawn 10 of the root's. The reader turns
// it into 10 units of the root's view box first, and the inner svg draws it 100 wide.
func TestAStrokeWidthInPercentIsAShareOfTheViewportItIsDrawnIn(test *testing.T) {
	test.Skip("hunter: a stroke-width in percent inherited into an inner svg is a share of the outer view box, ten times too wide here (severity 2, pre-existing)")
	inner := `<svg width="100" height="100" viewBox="0 0 10 10"%s><path d="M0 5 H10"/></svg>`
	for name, source := range map[string]string{
		"on a group":       `<g stroke="#000" stroke-width="10%">` + strings.Replace(inner, "%s", "", 1) + `</g>`,
		"on the inner svg": strings.Replace(inner, "%s", ` stroke="#000" stroke-width="10%"`, 1),
	} {
		drawn := mustRead(test, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100">`+source+`</svg>`).shapes[0]
		if want := 0.1 * math.Hypot(10, 10) / math.Sqrt2; math.Abs(drawn.strokeWidth-want) > 1e-9 {
			test.Errorf("%s: 10%% reads as %v units of the inner svg, want %v", name, drawn.strokeWidth, want)
		}
	}
}

// A use draws its shape in the use's own viewport, so the shape's lengths in percent are shares
// of that viewport, wherever the shape was defined. A circle of r 10% defined inside an inner svg
// whose view box is 10 wide, used in a root 100 wide, has a radius of 10, not of 1.
func TestAUsedShapesPercentsAreSharesOfTheUsesViewport(test *testing.T) {
	test.Skip("hunter: a used shape's lengths in percent stay shares of the viewport it was defined in, not the use's (severity 1, pre-existing)")
	drawing := mustRead(test, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100">`+
		`<svg width="100" height="100" viewBox="0 0 10 10"><defs><circle id="dot" r="10%"/></defs></svg>`+
		`<use href="#dot" x="50" y="50"/></svg>`)
	if left, want := placedEnd(drawing.shapes[0], 0), 50-10.0; !near(left, point{want, 50}) {
		test.Errorf("the used circle starts at %v, want (%v,50), a radius of 10", left, want)
	}
}

// SVG's numbers are decimal: "0x1p4" is not one, as it is not in CSS, so a stroke-width written
// so is refused and the stroke keeps its width of 1. strconv.ParseFloat, which the reader's
// lengths and percents go through, takes it as 16.
func TestAHexadecimalNumberIsNotALength(test *testing.T) {
	test.Skip("hunter: lengths written as hexadecimal floats (0x1p4, 0x1p4%) are read as numbers; SVG refuses them (severity 1, pre-existing)")
	for _, width := range []string{"0x1p4", "0x1p4%"} {
		drawn := mustRead(test, wideBox(`<path d="M0 0 H10" stroke="#000" stroke-width="`+width+`"/>`)).shapes[0]
		if drawn.strokeWidth != 1 {
			test.Errorf("stroke-width %s reads as %v, want the initial 1", width, drawn.strokeWidth)
		}
	}
}
