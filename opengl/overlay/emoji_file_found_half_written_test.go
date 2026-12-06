package overlay

import (
	"os"
	"path/filepath"
	"testing"
)

// cp empties an emoji font and writes it again piece by piece: a colour emoji font is some 10 MB,
// so for a moment it is there only in part. A program whose first emoji is asked for in that
// moment finds a font cut short; once cp has written it whole, the emoji must be drawn, as an
// emoji asked for at a new size while the file was emptied is (an unread font is asked again).
func TestAnEmojiFontFoundHalfWrittenIsReadOnceItIsWhole(test *testing.T) {
	test.Skip("hunter: fontFileEmoji.find reads the colour fonts once; one found cut short while cp writes it is dropped for good, and every emoji is then missing and kept so, even after the file is whole (severity 2, pre-existing)")
	font := colourTestFont(test)
	fonts := withFontFolder(test, map[string][]byte{"NotoColorEmoji.ttf": font[:len(font)/2]}) // cp is halfway
	path := filepath.Join(fonts.Folders[0], "NotoColorEmoji.ttf")
	_, systemEmoji := systemFontsIn(fonts.Folders)
	if _, found := systemEmoji.glyph(wave, 16); found {
		test.Fatal("the wave was drawn from half a file")
	}
	if err := os.WriteFile(path, font, 0o644); err != nil { // and cp writes it whole
		test.Fatal(err)
	}
	if _, found := systemEmoji.glyph(wave, 32); !found {
		test.Error("the wave is not drawn after its font file was written whole")
	}
}
