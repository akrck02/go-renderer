package svg

import "testing"

// CSS reads a unit whatever its case, so a file that writes 10MM means ten millimetres: about
// 37.8 units, which fill a view box 10 units wide.
func TestAUnitInCapitalsIsRead(test *testing.T) {
	for _, side := range []string{"10MM", "1In", "10PT", "1PC", "1CM", "40PX"} {
		source := `<svg viewBox="0 0 10 10"><rect width="` + side + `" height="` + side + `"/></svg>`
		if covered := opacityAt(test, source, 10, 10, 5, 5); covered < 0.99 {
			test.Errorf("a square %s wide covers the middle %.2f, want it covered", side, covered)
		}
	}
}

// A paint's fallback colour is for a gradient that is not there. A gradient that is there but has
// no stops, of its own or through the one it takes them from, paints nothing, as SVG says.
func TestAGradientWithoutStopsPaintsNothingWhateverTheFallback(test *testing.T) {
	for name, gradient := range map[string]string{
		"no stops":           `<linearGradient id="shade"/>`,
		"from a missing one": `<linearGradient id="shade" href="#missing"/>`,
		"in a loop of two":   `<linearGradient id="shade" href="#other"/><linearGradient id="other" href="#shade"/>`,
	} {
		source := `<svg viewBox="0 0 10 10">` + gradient + `<rect fill="url(#shade) #00ff00" width="10" height="10"/></svg>`
		if covered := opacityAt(test, source, 10, 10, 5, 5); covered > 0 {
			test.Errorf("%s: the middle is %.2f covered, want nothing painted", name, covered)
		}
	}
}
