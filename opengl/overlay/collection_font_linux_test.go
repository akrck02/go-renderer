//go:build linux

package overlay

import "testing"

// Hunter q, round 129: a font collection (.ttc), as fontconfig may name for the desktop.

// collectionFamily is a family shipped as a collection on Debian and Ubuntu (fonts-wqy-zenhei),
// as the Noto CJK fonts a Chinese or Japanese desktop draws with are elsewhere.
const collectionFamily = "WenQuanYi Zen Hei"

// fontconfig names a collection (.ttc) for a family as readily as a single font: a desktop set to
// a CJK family gets one from desktopFonts. Whatever it hands out, a painter must read, or
// SystemFonts gives a program fonts that NewPainter refuses. (This machine's WenQuanYi has a table
// off the four-byte boundary x/image asks for, so it is not handed out at all; a collection that
// x/image reads is drawn with, as TestAFontOfACollectionIsDrawnWith shows.)
func TestAFontCollectionFontconfigNamesCanBePaintedWith(test *testing.T) {
	for _, family := range []string{collectionFamily, collectionFamily + " Mono"} {
		matched := matchedFont(family)
		if matched.data == nil {
			continue // none, or one a painter cannot read: not handed out
		}
		if _, err := NewPainter(Fonts{Regular: matched.data, regularIndex: matched.index, Folders: []string{}}); err != nil {
			test.Errorf("fontconfig's %s for %q is handed out, and a painter refuses it: %v", matched.path, family, err)
		}
	}
	fonts, err := desktopFonts()
	if err != nil {
		test.Skip("no desktop fonts here")
	}
	if _, err := NewPainter(fonts); err != nil {
		test.Fatalf("the desktop's fonts are refused: %v", err)
	}
}
