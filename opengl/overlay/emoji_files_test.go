package overlay

import (
	"github.com/akrck02/go-renderer/internal/colourfont/colourfonttest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// emptiedLater writes a colour emoji font in a folder of its own and gives the emoji fonts of
// that folder, and a function that empties the file as cp does before writing it again.
func emptiedLater(test *testing.T) (*fontFileEmoji, func()) {
	test.Helper()
	if runtime.GOOS == "windows" || runtime.GOOS == "js" {
		test.Skip("this system reads fonts whole")
	}
	folder := test.TempDir()
	path := filepath.Join(folder, "NotoColorEmoji.ttf")
	if err := os.WriteFile(path, colourfonttest.Font(wave), 0o644); err != nil {
		test.Fatal(err)
	}
	empty := func() {
		if err := os.Truncate(path, 0); err != nil {
			test.Fatal(err)
		}
	}
	return newFontFileEmoji([]string{folder}), empty
}

// The colour emoji font stays mapped as long as the program draws (q161): an emoji at a new size
// reads it again, and a file emptied since must cost that emoji, not the program.
func TestAnEmojiOfAFontFileEmptiedSinceIsNotDrawn(test *testing.T) {
	files, empty := emptiedLater(test)
	if _, answer := files.emoji(wave, 16); answer != emojiFound {
		test.Fatal("the wave is in the font")
	}
	empty()
	if _, answer := files.emoji(wave, 40); answer != emojiUnread {
		test.Fatalf("an emoji of a file emptied on disk was answered %v, not emojiUnread: asked again", answer)
	}
}

// While a colour font file found cannot be read yet, an emoji the others lack is not missing for
// good (emojiUnread): at the size it was first asked for, it is drawn once the file is whole.
func TestAnEmojiAskedForBeforeItsFontIsWholeIsDrawnAtThatSizeOnceItIs(test *testing.T) {
	font := colourfonttest.Font(wave)
	fonts := withFontFolder(test, map[string][]byte{"NotoColorEmoji.ttf": font[:len(font)/2]}) // cp is halfway
	_, systemEmoji := systemFontsIn(fonts.Folders)
	if _, found := systemEmoji.glyph(wave, 16); found {
		test.Fatal("the wave was drawn from half a file")
	}
	if err := os.WriteFile(filepath.Join(fonts.Folders[0], "NotoColorEmoji.ttf"), font, 0o644); err != nil {
		test.Fatal(err)
	}
	if _, found := systemEmoji.glyph(wave, 16); !found {
		test.Error("the wave is not drawn at 16 pixels once its font file is whole")
	}
}
