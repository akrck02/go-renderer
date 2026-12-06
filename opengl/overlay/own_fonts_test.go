package overlay

import (
	"os"
	"testing"

	"github.com/akrck02/go-renderer/opengl/overlay/lucide"
)

// readFontFile reads a font of the repository for a test, which then gives it in Fonts.
func readFontFile(test testing.TB, path string) []byte {
	test.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		test.Fatal(err)
	}
	return data
}

// A program's Fonts.Icons replaces the built-in Lucide: the cut icon font, given there, holds the
// icons of SmallIcons and lacks the others, whatever the build carries.
func TestTheIconsAProgramGivesReplaceTheBuiltInOnes(test *testing.T) {
	loaded, err := loadFonts(Fonts{Regular: readFontFile(test, "smallfonts/Go-Regular.ttf"), Icons: readFontFile(test, "lucide/lucide-small.ttf")})
	if err != nil {
		test.Fatal(err)
	}
	icons := loaded.face(iconFace, 16)
	kept, _ := lucide.Codepoint("anchor")
	if !loaded.hasOwnGlyph(icons, kept) {
		test.Error("the given icon font does not draw anchor, one of SmallIcons")
	}
	left, found := lucide.Codepoint("bike")
	if found && loaded.hasOwnGlyph(icons, left) {
		test.Error("the icons drew bike, which the given font lacks: the built-in font was used")
	}
}
