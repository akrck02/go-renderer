package svg

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// A gradient is drawn as the plain colour of its stops' average, wherever it is defined.
func TestAGradientIsTheAverageOfItsStops(test *testing.T) {
	drawing := mustRead(test, document(
		`<path fill="url(#warm)" d="M0 0 L1 1"/>`+
			`<defs><linearGradient id="warm"><stop offset="0" stop-color="#ff0000"/><stop offset="1" stop-color="#0000ff"/></linearGradient></defs>`))
	if want := draw2d.MustHex("#800080"); !closeColour(drawing.shapes[0].fill.colour, want) {
		test.Errorf("the gradient is drawn in %v, want about %v", drawing.shapes[0].fill.colour, want)
	}
}

// A fill may name a gradient and, after it, the colour to use when the gradient is not found:
// "url(#shade) #00ff00", as SVG's paint grammar allows. The colour after the url is a fallback,
// so the gradient is drawn when it is there, and the fallback when it is not; either way the
// shape is painted.
func TestAPaintWithAFallbackColourIsDrawn(test *testing.T) {
	gradient := `<linearGradient id="shade"><stop stop-color="#ff0000"/></linearGradient>`
	for name, want := range map[string][3]uint8{
		gradient + `<rect fill="url(#shade) #00ff00" width="10" height="10"/>`: {255, 0, 0},
		`<rect fill="url(#missing) #00ff00" width="10" height="10"/>`:          {0, 255, 0},
	} {
		picture := mustRead(test, `<svg viewBox="0 0 10 10">`+name+`</svg>`).Picture(10, 10)
		pixel := picture.Pixels.NRGBAAt(5, 5)
		if got := [3]uint8{pixel.R, pixel.G, pixel.B}; got != want || pixel.A != 255 {
			test.Errorf("%s: the middle is %v, want %v and opaque", name, pixel, want)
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

// A stop without a stop-color is black, as SVG says, so a gradient of one such stop paints black.
func TestAStopWithoutAColourIsBlack(test *testing.T) {
	drawing := mustRead(test, document(
		`<path fill="url(#plain)" d="M0 0 L1 1"/><defs><linearGradient id="plain"><stop offset="0"/></linearGradient></defs>`))
	if fill := drawing.shapes[0].fill.colour; fill != (draw2d.Color{0, 0, 0, 1}) {
		test.Errorf("the gradient is drawn in %v, want black", fill)
	}
}
