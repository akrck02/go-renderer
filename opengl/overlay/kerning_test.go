package overlay

import (
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

// The Go fonts have no kerning pairs, so lines in them never ask the font about a pair of letters.
func TestTheGoFontsAreKnownNotToKern(test *testing.T) {
	if hasKerning(fontSource{data: goregular.TTF}) {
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
		if !hasKerning(fontSource{data: data}) {
			test.Errorf("%v was taken to have no kerning", data)
		}
	}
}

// In a collection each font has its own table directory, found through the collection's header;
// a header too short to hold the one asked for is taken to kern.
func TestAFontOfACollectionIsReadFromItsOwnDirectory(test *testing.T) {
	collection := make([]byte, 16)
	copy(collection, collectionTag)
	collection[11] = 1 // one font
	collection[15] = 40
	if offset, found := directoryOf(fontSource{collection, 0}); !found || offset != 40 {
		test.Fatalf("the first font's directory is at %d (found %v), not 40", offset, found)
	}
	if _, found := directoryOf(fontSource{collection, 1}); found {
		test.Fatal("a second font the header has no room for was found")
	}
	if hasKerning(fontSource{collection, 0}) != true {
		test.Fatal("a directory past the end of the file was read as having no kerning")
	}
}
