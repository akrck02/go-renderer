//go:build linux

package fontfiles

import "testing"

// Hunter q, round 129: a font collection (.ttc), as fontconfig may name for the desktop.

// collectionFamily is a family shipped as a collection on Debian and Ubuntu (fonts-wqy-zenhei),
// as the Noto CJK fonts a Chinese or Japanese desktop draws with are elsewhere.
const collectionFamily = "WenQuanYi Zen Hei"

// fontconfig names a collection (.ttc) for a family as readily as a single font. Whatever font of
// it is handed out, Parse (what a painter reads its fonts with) must read. (This machine's
// WenQuanYi has a table off the four-byte boundary x/image asks for, so it is not handed out.)
func TestAFontCollectionFontconfigNamesCanBePaintedWith(test *testing.T) {
	for _, family := range []string{collectionFamily, collectionFamily + " Mono"} {
		matched := matchedFont(family)
		if matched.data == nil {
			continue // none, or one a painter cannot read: not handed out
		}
		if _, err := Parse(matched.data, matched.index); err != nil {
			test.Errorf("fontconfig's %s for %q is handed out, and a painter refuses it: %v", matched.path, family, err)
		}
	}
}
