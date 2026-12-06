package svg

import "testing"

// A fill may name a gradient and, after it, the colour to use when the gradient is not found:
// "url(#shade) #00ff00", as SVG's paint grammar allows. The colour after the url is a fallback,
// so the gradient is drawn when it is there, and the fallback when it is not; either way the
// shape is painted.
func TestAPaintWithAFallbackColourIsDrawn(test *testing.T) {
	test.Skip("hunter: a paint written url(#id) with a fallback colour after it draws nothing; readPaint keeps \"id) #00ff00\" as the id (severity 2, pre-existing)")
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
