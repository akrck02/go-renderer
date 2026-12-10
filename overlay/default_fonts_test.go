package overlay

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/akrck02/go-renderer/overlay/lucide"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// cutFace opens a font at a size as the overlay does (fonts.face).
func cutFace(test *testing.T, data []byte, size int) font.Face {
	test.Helper()
	parsed, err := opentype.Parse(data)
	if err != nil {
		test.Fatal(err)
	}
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingVertical})
	if err != nil {
		test.Fatal(err)
	}
	return face
}

// sameDrawing tells whether two faces draw a character with the same pixels and advance.
func sameDrawing(whole, cut font.Face, character rune) bool {
	wholeBounds, wholeMask, wholePoint, wholeAdvance, wholeFound := whole.Glyph(fixed.Point26_6{}, character)
	cutBounds, cutMask, cutPoint, cutAdvance, cutFound := cut.Glyph(fixed.Point26_6{}, character)
	if !wholeFound || !cutFound || wholeBounds != cutBounds || wholeAdvance != cutAdvance {
		return false
	}
	for y := range wholeBounds.Dy() {
		for x := range wholeBounds.Dx() {
			if wholeMask.At(wholePoint.X+x, wholePoint.Y+y) != cutMask.At(cutPoint.X+x, cutPoint.Y+y) {
				return false
			}
		}
	}
	return true
}

// The fonts a build with the smallfonts tag embeds draw every character they keep as the whole
// fonts do, pixel for pixel, with the same advances and kerning: cutting them only leaves
// characters out.
func TestTheSmallFontsDrawWhatTheyKeepAsTheWholeFonts(test *testing.T) {
	cuts := map[string][]byte{"Go-Regular.ttf": goregular.TTF, "Go-Medium.ttf": gomedium.TTF, "Go-Bold.ttf": gobold.TTF, "Go-Mono-Bold.ttf": gomonobold.TTF}
	for name, wholeData := range cuts {
		cutData, err := os.ReadFile(filepath.Join("smallfonts", name))
		if err != nil {
			test.Fatal(err)
		}
		for _, size := range []int{11, 24} {
			compareCutFont(test, name, size, cutFace(test, wholeData, size), cutFace(test, cutData, size))
		}
	}
}

// compareCutFont reports each common character a cut font draws otherwise than the whole one, and
// each of a few pairs it kerns otherwise.
func compareCutFont(test *testing.T, name string, size int, whole, cut font.Face) {
	test.Helper()
	for _, character := range commonCharacters() {
		if !sameDrawing(whole, cut, character) {
			test.Errorf("%s at %d pixels draws %q otherwise than the whole font", name, size, character)
		}
	}
	for _, pair := range []string{"AV", "To", "Wa", "LT", "yo"} {
		first, second := rune(pair[0]), rune(pair[1])
		if whole.Kern(first, second) != cut.Kern(first, second) {
			test.Errorf("%s at %d pixels kerns %q otherwise than the whole font", name, size, pair)
		}
	}
}

// Lucide's cut, which the smallfonts tag embeds, draws each of SmallIcons as the whole font does,
// and is smaller than it.
func TestTheSmallLucideFontDrawsItsIconsAsTheWholeOne(test *testing.T) {
	wholeIcons, err := os.ReadFile("lucide/lucide.ttf")
	if err != nil {
		test.Fatal(err)
	}
	cutIcons, err := os.ReadFile(filepath.Join("lucide", "lucide-small.ttf"))
	if err != nil {
		test.Fatal(err)
	}
	whole, cut := cutFace(test, wholeIcons, 24), cutFace(test, cutIcons, 24)
	for _, name := range lucide.SmallIcons {
		character, found := lucide.Codepoint(name)
		if !found || !sameDrawing(whole, cut, character) {
			test.Errorf("the small Lucide font draws %q otherwise than the whole font", name)
		}
	}
	if bytes.Equal(wholeIcons, cutIcons) {
		test.Error("the small Lucide font is the whole one")
	}
}

// withBuiltInFonts gives fonts what the build left out of the overlay, so that a test of drawing
// and measuring proves the same thing in every build: the Go fonts for each text face left empty,
// built with the ownfonts tag, and the whole of Lucide for the icons, built with ownicons. A face
// given in the default build takes the place of the built-in one just as one given here does.
// Built without those tags, fonts is returned as it is.
func withBuiltInFonts(test testing.TB, fonts Fonts) Fonts {
	test.Helper()
	if defaultFonts.regular == nil {
		fonts.Regular = givenOr(fonts.Regular, goregular.TTF)
		fonts.Medium = givenOr(fonts.Medium, gomedium.TTF)
		fonts.Bold = givenOr(fonts.Bold, gobold.TTF)
		fonts.Mono = givenOr(fonts.Mono, gomonobold.TTF)
	}
	if lucide.Font() == nil && fonts.Icons == nil {
		fonts.Icons = readFontFile(test, "lucide/lucide.ttf")
	}
	return fonts
}

// givenOr is a font given, or builtIn when none was.
func givenOr(given, builtIn []byte) []byte {
	if given == nil {
		return builtIn
	}
	return given
}
