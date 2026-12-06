package svg

import "testing"

// A use draws a copy of the shape it refers to, and the copy keeps the shape's own properties,
// display among them: a shape with display none is drawn by no use of it, as a browser draws
// none. A shape hidden by visibility is a different case: a use may show it again.
func TestAUseOfAShapeWithDisplayNoneDrawsNothing(test *testing.T) {
	for _, shape := range []string{
		`<rect id="square" width="10" height="10" display="none"/>`,
		`<rect id="square" width="10" height="10" style="display:none"/>`,
	} {
		source := `<svg viewBox="0 0 10 10">` + shape + `<use href="#square"/></svg>`
		if covered := opacityAt(test, source, 10, 10, 5, 5); covered > 0 {
			test.Errorf("%s used: the middle is %.2f covered, want nothing drawn", shape, covered)
		}
	}
}
