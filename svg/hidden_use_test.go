package svg

import "testing"

// A use is drawn as the shape it refers to, but the use itself may say it is not shown: SVG then
// draws nothing, as display none and visibility hidden on any shape do. Icons hide a variant this
// way and show another; drawing it anyway paints both, one over the other.
func TestAUseThatIsNotShownDrawsNothing(test *testing.T) {
	test.Skip("hunter: a use with display none or visibility hidden is drawn anyway; start reads the use before its own display and visibility are looked at (severity 2, pre-existing)")
	definitions := `<defs><rect id="square" width="10" height="10"/></defs>`
	for name, use := range map[string]string{
		"display none":          `<use href="#square" display="none"/>`,
		"display none by style": `<use href="#square" style="display:none"/>`,
		"visibility hidden":     `<use href="#square" visibility="hidden"/>`,
		"in a hidden group":     `<g visibility="hidden"><use href="#square"/></g>`,
	} {
		source := `<svg viewBox="0 0 10 10">` + definitions + use + `</svg>`
		if covered := opacityAt(test, source, 10, 10, 5, 5); covered > 0 {
			test.Errorf("%s: the middle is %.2f covered, want nothing drawn", name, covered)
		}
	}
}
