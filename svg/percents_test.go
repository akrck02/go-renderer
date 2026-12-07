package svg

import (
	"maps"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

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
// stroke-width, stroke-dashoffset and each of stroke-dasharray of its diagonal over √2; a dash
// list may mix percents and numbers.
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
		{`<path d="M0 50 H200" ` + stroke + `stroke-width="3%" stroke-dasharray="10%, 5" stroke-dashoffset="2%"/>`,
			`<path d="M0 50 H200" ` + stroke + `stroke-width="` + shareOf(3, diagonal) + `" stroke-dasharray="` +
				shareOf(10, diagonal) + ` 5" stroke-dashoffset="` + shareOf(2, diagonal) + `"/>`},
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
	drawing := mustRead(test, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100">`+
		`<svg width="100" height="100" viewBox="0 0 10 10"><defs><circle id="dot" r="10%"/></defs></svg>`+
		`<use href="#dot" x="50" y="50"/></svg>`)
	if left, want := placedEnd(drawing.shapes[0], 0), 50-10.0; !near(left, point{want, 50}) {
		test.Errorf("the used circle starts at %v, want (%v,50), a radius of 10", left, want)
	}
}

// A use inside an inner svg draws its shape in the inner svg's viewport: its radius, place and
// stroke in percent are shares of the inner view box.
func TestAUseInsideAnInnerSVGTakesItsPercentsFromTheInnerViewBox(test *testing.T) {
	used := mustRead(test, hundredUnits(`<defs><circle id="dot" r="10%" stroke="#000" stroke-width="10%"/></defs>`+
		`<svg width="100" height="100" viewBox="0 0 10 10"><use href="#dot" x="50%" y="50%"/></svg>`)).shapes[0]
	if left := placedEnd(used, 0); !near(left, point{40, 50}) || math.Abs(used.strokeWidth-1) > 1e-9 {
		test.Errorf("the use inside the inner svg starts at %v with a stroke %v; want (40,50) and 1 inner unit", left, used.strokeWidth)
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

// Uses share their shape's attributes, so each use's percents must start from the shape as
// written: a circle of r 10% used in the root, in an inner svg 10 wide, then in the root again,
// has a radius of 10, then 1, then 10.
func TestEachUseResolvesItsShapesPercentsAfresh(test *testing.T) {
	drawing := mustRead(test, hundredUnits(`<defs><circle id="dot" r="10%"/></defs><use href="#dot" x="50" y="50"/>`+
		`<svg width="100" height="100" viewBox="0 0 10 10"><use href="#dot" x="5" y="5"/></svg>`+
		`<use href="#dot" x="50" y="50"/>`))
	for index, want := range []point{{40, 50}, {40, 50}, {40, 50}} {
		if left := placedEnd(drawing.shapes[index], 0); !near(left, want) {
			test.Errorf("use %d starts at %v, want %v", index+1, left, want)
		}
	}
}

// Every use of a shape reads the one map of its attributes, so a use must never write it: what
// it resolves in its viewport lives in a map of its own. Then no later use, and no reader that
// keeps the map, can see another use's numbers.
func TestAUseLeavesItsShapesAttributesAsWritten(test *testing.T) {
	written := attributes{"id": "dot", "r": "10%", "cx": "50%", "fill": "#000"}
	reader := &documentReader{drawing: &Drawing{}, definitions: map[string]definition{"dot": {"circle", maps.Clone(written)}},
		usedOutlines: map[string]outline{}}
	placed := frame{look: startingLook, placement: identity, viewBox: rectangle{0, 0, 100, 100}}
	if err := reader.addUse(attributes{"href": "#dot"}, placed); err != nil {
		test.Fatal(err)
	}
	if shape := reader.definitions["dot"].all; !maps.Equal(shape, written) {
		test.Errorf("after a use the shape holds %v, want %v as written", shape, written)
	}
	if len(reader.drawing.shapes) != 1 {
		test.Errorf("the use drew %d shapes, want 1", len(reader.drawing.shapes))
	}
}
