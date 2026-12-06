package overlay

import (
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

// The Go fonts have no kerning pairs, so lines in them never ask the font about a pair of letters.
func TestTheGoFontsAreKnownNotToKern(test *testing.T) {
	if hasKerning(goregular.TTF) {
		test.Fatal("Go Regular was taken to have kerning pairs")
	}
	loaded, err := loadFonts(Fonts{Regular: goregular.TTF, Folders: []string{}})
	if err != nil {
		test.Fatal(err)
	}
	if loaded.kerningFaces.has(regularFace) {
		test.Fatal("the regular face in Go Regular is marked as kerning")
	}
}

// A font that kerns («AV» closer) is known to, so its pairs are still asked for.
func TestASystemFontWithKerningIsKnownToKern(test *testing.T) {
	fonts, err := SystemFonts()
	if err != nil {
		test.Skip("no system font to try kerning with")
	}
	loaded, err := loadFonts(fonts)
	if err != nil {
		test.Fatal(err)
	}
	if loaded.face(regularFace, 40).Kern('A', 'V') == 0 {
		test.Skip("the system font has no kerning for «AV»")
	}
	if !loaded.kerningFaces.has(regularFace) {
		test.Fatal("a font that kerns «AV» is marked as not kerning")
	}
}

// A file too short to hold a table directory is taken to kern: asking costs time, never a pair.
func TestAFontFileWithoutADirectoryIsTakenToKern(test *testing.T) {
	for _, data := range [][]byte{nil, make([]byte, 11), {0, 1, 0, 0, 0, 9, 0, 0, 0, 0, 0, 0}} {
		if !hasKerning(data) {
			test.Errorf("%v was taken to have no kerning", data)
		}
	}
}
