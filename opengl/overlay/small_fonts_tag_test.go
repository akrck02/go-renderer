//go:build smallfonts && !ownfonts && !ownicons

package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/opengl/overlay/lucide"
)

// largestSmallFont is more than any of the cut fonts weighs, in bytes; the whole ones weigh 150 KB
// and more, and Lucide 900 KB.
const largestSmallFont = 32 * 1024

// Built with the smallfonts tag, the overlay draws with the cut fonts: each small, every
// character it draws on its own there, and only SmallIcons drawn as icons.
func TestTheSmallfontsTagBuildsInTheCutFonts(test *testing.T) {
	for _, data := range [][]byte{defaultFonts.regular, defaultFonts.medium, defaultFonts.bold, defaultFonts.mono, lucide.Font()} {
		if len(data) == 0 || len(data) > largestSmallFont {
			test.Errorf("a built-in font weighs %d bytes, want a cut one", len(data))
		}
	}
	loaded, err := loadFonts(Fonts{Folders: []string{}})
	if err != nil {
		test.Fatal(err)
	}
	for _, name := range []faceName{textFace, strongFace, regularFace, monoFace} {
		for _, character := range listPrebuiltCharacters() {
			if _, found := loaded.face(name, 16).GlyphAdvance(character); !found {
				test.Errorf("face %d lacks %q", name, character)
			}
		}
	}
	for _, name := range lucide.SmallIcons {
		if character, found := lucide.Codepoint(name); !found || !loaded.drawsIcon(character) {
			test.Errorf("the icon %q is not built in", name)
		}
	}
	if _, found := lucide.Codepoint("sailboat-wheel-that-is-not-kept"); found {
		test.Error("an unknown icon is known")
	}
	if bike, _ := lucide.Codepoint("bike"); loaded.drawsIcon(bike) {
		test.Error("the cut icon font draws bike, an icon outside SmallIcons")
	}
}
