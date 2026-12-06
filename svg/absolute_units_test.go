package svg

import "testing"

// SVG lengths may carry an absolute unit: 1in is 96 user units, 1cm is 96/2.54, 1mm a tenth of
// that, 1pt is 96/72 and 1pc twelve points. Files exported from drawing programs and print tools
// write them; a rectangle 10mm wide is about 37.8 units, and fills a view box 10 units wide.
func TestALengthWithAnAbsoluteUnitIsRead(test *testing.T) {
	test.Skip("hunter: a length in mm, cm, in, pt or pc is not read, so a rect of width 10mm is not drawn at all; length only takes px (severity 2, pre-existing)")
	for _, side := range []string{"10mm", "1cm", "1in", "10pt", "1pc"} {
		source := `<svg viewBox="0 0 10 10"><rect width="` + side + `" height="` + side + `"/></svg>`
		if covered := opacityAt(test, source, 10, 10, 5, 5); covered < 0.99 {
			test.Errorf("a square %s wide covers the middle %.2f, want it covered", side, covered)
		}
	}
}
