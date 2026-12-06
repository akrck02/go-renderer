package svg

import (
	"bytes"
	"testing"
)

// A dash pattern's lengths may carry units as any other length does: "4px 2px" is the pattern
// "4 2", and "1in 0.5in" is "96 48". Reading only the first number and repeating it turns a
// dash and a shorter gap into dashes and gaps of one length.
func TestADashPatternWithUnitsIsTheSamePatternInUserUnits(test *testing.T) {
	test.Skip("hunter: stroke-dasharray stops at the first unit, so \"4px 2px\" is drawn as \"4 4\" and \"1in 0.5in\" as \"1 1\" (severity 2, pre-existing)")
	line := func(pattern string) []byte {
		source := `<svg viewBox="0 0 200 4"><path d="M0 2 H200" stroke="#000" stroke-width="2" stroke-dasharray="` + pattern + `"/></svg>`
		return mustRead(test, source).Picture(200, 4).Pixels.Pix
	}
	for written, plain := range map[string]string{"4px 2px": "4 2", "4px,2px": "4,2", "1in 0.5in": "96 48", "2pt 1pt": "2.6666666666666665 1.3333333333333333"} {
		if !bytes.Equal(line(written), line(plain)) {
			test.Errorf("the pattern %q is not drawn as %q", written, plain)
		}
	}
}
