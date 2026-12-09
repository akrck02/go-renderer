//go:build linux

package overlay

import "testing"

// Whatever SystemFonts hands out (a desktop set to a CJK family gets a font of
// a collection, .ttc, from fontconfig), a painter must read, or a program is given fonts that
// NewPainter refuses. fontfiles tests the collection fontconfig names itself; a collection that
// x/image reads is drawn with, as TestAFontOfACollectionIsDrawnWith shows.
func TestTheSystemsFontsCanBePaintedWith(test *testing.T) {
	fonts, err := SystemFonts()
	if err != nil {
		test.Skip("no system fonts here")
	}
	if _, err := NewPainter(withBuiltInFonts(test, fonts)); err != nil {
		test.Fatalf("the desktop's fonts are refused: %v", err)
	}
}
