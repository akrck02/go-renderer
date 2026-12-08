//go:build smallfonts

package overlay

import "testing"

// Built with the smallfonts tag, whose own Lucide has only SmallIcons, a program that gives the
// whole of Lucide in Fonts.Icons draws every icon of it: the font it gave replaces the cut one, so
// the cut's list no longer says which icons exist. (The name holds "Small" so that CI's smallfonts
// run, -run Small, runs it.)
func TestASmallFontsBuildDrawsEveryIconOfTheFontItIsGiven(test *testing.T) {
	anchorQuads, _ := paintedIcon(test, "lucide/lucide.ttf", "anchor")
	shipQuads, warnings := paintedIcon(test, "lucide/lucide.ttf", "ship")
	if shipQuads != anchorQuads || len(warnings) != 0 {
		test.Errorf("the ship icon of the given Lucide drew %d quads (an anchor %d) and warned %q", shipQuads, anchorQuads, warnings)
	}
}
