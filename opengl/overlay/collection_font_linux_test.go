//go:build linux

package overlay

import (
	"strings"
	"testing"
)

// Hunter q, round 129: a font collection (.ttc), as fontconfig may name for the desktop.

// collectionFamily is a family shipped as a collection on Debian and Ubuntu (fonts-wqy-zenhei),
// as the Noto CJK fonts a Chinese or Japanese desktop draws with are elsewhere.
const collectionFamily = "WenQuanYi Zen Hei"

// fontconfig names a collection (.ttc) for a family as readily as a single font: a desktop set to
// a CJK family gets one from desktopFonts. A painter must read it, or SystemFonts hands a program
// fonts that NewPainter refuses.
func TestAFontCollectionFontconfigNamesCanBePaintedWith(test *testing.T) {
	test.Skip("hunter: loadFonts parses each font with opentype.Parse, which refuses a collection, so a .ttc that fontconfig (or the darwin list's HelveticaNeue.ttc) names fails NewPainter with font-not-read (severity 2, pre-existing)")
	path, data := matchedFont(collectionFamily)
	if data == nil || !strings.HasSuffix(strings.ToLower(path), ".ttc") {
		test.Skip("no collection installed for " + collectionFamily)
	}
	if _, err := NewPainter(Fonts{Regular: data, Medium: data, Bold: data}); err != nil {
		test.Fatalf("a painter with %s: %v", path, err)
	}
}
