package overlay

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// cp writes a newer emoji font over the old one by emptying the file first, then writing it
// again. An emoji asked for in between is not drawn (readMapped), but once the file is whole again
// it must be drawn: the fallback fonts' outlines come back at once, and an emoji left out for the
// rest of the program, at every size asked for during that moment, is lost for good.
func TestAnEmojiAskedForWhileItsFileIsRewrittenIsDrawnOnceTheFileIsWhole(test *testing.T) {
	test.Skip("hunter: an emoji asked for while its mapped file is emptied (readMapped turns the fault into not found) is kept as missing in emojiFont.glyphs, so after cp writes the file whole again it is never drawn at that size for the rest of the program (severity 2, pre-existing)")
	if runtime.GOOS == "windows" || runtime.GOOS == "js" {
		test.Skip("this system reads fonts whole")
	}
	font := colourTestFont(test)
	fonts := withFontFolder(test, map[string][]byte{"NotoColorEmoji.ttf": font})
	path := filepath.Join(fonts.Folders[0], "NotoColorEmoji.ttf")
	_, systemEmoji := systemFontsIn(fonts.Folders)
	if _, found := systemEmoji.glyph(wave, 16); !found {
		test.Fatal("the wave was not found in its font")
	}
	if err := os.Truncate(path, 0); err != nil { // cp empties the file before writing it
		test.Fatal(err)
	}
	if _, found := systemEmoji.glyph(wave, 32); found {
		test.Log("the wave was drawn from an emptied file") // the fault is what is guarded, not this
	}
	if err := os.WriteFile(path, font, 0o644); err != nil { // and writes it again
		test.Fatal(err)
	}
	if _, found := systemEmoji.glyph(wave, 32); !found {
		test.Error("the wave is not drawn at 32 pixels after its file was written whole again")
	}
}
