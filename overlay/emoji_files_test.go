package overlay

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/akrck02/go-renderer/overlay/internal/colourfont/colourfonttest"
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

// The colour emoji font stays mapped as long as the program draws: an emoji at a new size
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

// cp empties an emoji font and writes it again piece by piece: a colour emoji font is some 10 MB,
// so for a moment it is there only in part. An emoji the other fonts lack, asked for in that
// moment, is not missing for good (emojiUnread): once the file is whole it is drawn, at the size
// first asked for and at a new one.
func TestAnEmojiAskedForBeforeItsFontIsWholeIsDrawnOnceItIs(test *testing.T) {
	font := colourfonttest.Font(wave)
	for _, laterSize := range []int{16, 32} {
		fonts := withFontFolder(test, map[string][]byte{"NotoColorEmoji.ttf": font[:len(font)/2]}) // cp is halfway
		_, systemEmoji := systemFontsIn(fonts.Folders)
		if _, found := systemEmoji.glyph(wave, 16); found {
			test.Fatal("the wave was drawn from half a file")
		}
		if err := os.WriteFile(filepath.Join(fonts.Folders[0], "NotoColorEmoji.ttf"), font, 0o644); err != nil {
			test.Fatal(err)
		}
		if _, found := systemEmoji.glyph(wave, laterSize); !found {
			test.Errorf("the wave is not drawn at %d pixels once its font file is whole", laterSize)
		}
	}
}

func TestEveryColourFontIsLookedIn(test *testing.T) {
	flags := colourfonttest.Font('🇦') // a font that reads, with a flag's letter only
	fonts := withFontFolder(test, map[string][]byte{"NotoColorEmojiFlags.ttf": flags, "NotoColorEmojiLegacy.ttf": colourfonttest.Font(wave)})
	_, systemEmoji := systemFontsIn(fonts.Folders)
	if _, found := systemEmoji.glyph(wave, 16); !found {
		test.Fatal("the wave is in the second colour font")
	}
}

// Hiding a font by renaming it, as one does to see how a phone without it behaves, must hide it.
func TestARenamedEmojiFontIsNotRead(test *testing.T) {
	fonts := withFontFolder(test, map[string][]byte{"NotoColorEmoji.ttf.hidden": colourfonttest.Font(wave)})
	_, systemEmoji := systemFontsIn(fonts.Folders)
	if _, found := systemEmoji.glyph(wave, 16); found {
		test.Fatal("a file that is not named as a font was read as one")
	}
}

// cp writes a newer emoji font over the old one by emptying the file first, then writing it again.
// An emoji asked for in between is not drawn (fontfiles.ReadMapped), but once the file is whole
// again it must be drawn: the fallback fonts' outlines come back at once, and an emoji left out for
// the rest of the program, at every size asked for during that moment, is lost for good.
func TestAnEmojiAskedForWhileItsFileIsRewrittenIsDrawnOnceTheFileIsWhole(test *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "js" {
		test.Skip("this system reads fonts whole")
	}
	font := colourfonttest.Font(wave)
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

// flagLetter is a regional indicator, half of a flag: in the whole emoji font and in the one for
// flags alone.
const flagLetter = '\U0001F1EA'

// solidPNG is a 4 × 4 PNG of one colour, as colourfonttest draws its picture.
func solidPNG(test *testing.T, colour color.NRGBA) []byte {
	picture := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			picture.Set(x, y, colour)
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		test.Fatal(err)
	}
	return encoded.Bytes()
}

// An emoji is drawn from the first colour font that has it, the whole set before the one for
// flags alone. While the whole set is half written (cp is copying it), a flag comes from the flags
// font; once the whole set is read, a flag asked for at a new size comes from it, picture and
// metrics together, not the whole set's metrics around the flags font's picture decoded before.
func TestAnEmojiAtANewSizeComesWhollyFromTheFirstFontOnceItIsRead(test *testing.T) {
	red, darkRed := color.NRGBA{255, 0, 0, 255}, color.NRGBA{128, 0, 0, 255}
	whole := colourfonttest.Font(flagLetter) // its picture is red
	flags := bytes.Replace(whole, solidPNG(test, red), solidPNG(test, darkRed), 1)
	if bytes.Equal(flags, whole) || len(flags) != len(whole) {
		test.Fatal("the flags font's picture is not a dark red one of the same length")
	}
	fonts := withFontFolder(test, map[string][]byte{
		"NotoColorEmoji.ttf":      whole[:len(whole)/2], // cp is halfway
		"NotoColorEmojiFlags.ttf": flags,
	})
	_, systemEmoji := systemFontsIn(fonts.Folders)
	if glyph, found := systemEmoji.glyph(flagLetter, 16); !found || colourAtMiddle(glyph) != darkRed {
		test.Fatal("the flag is not drawn from the flags font while the whole set is half written")
	}
	if err := os.WriteFile(filepath.Join(fonts.Folders[0], "NotoColorEmoji.ttf"), whole, 0o644); err != nil {
		test.Fatal(err)
	}
	glyph, found := systemEmoji.glyph(flagLetter, 32)
	if !found {
		test.Fatal("the flag is not drawn once the whole set is written")
	}
	if got := colourAtMiddle(glyph); got != red {
		test.Errorf("the flag at a new size has the whole set's metrics around a picture of %v, not the whole set's %v", got, red)
	}
}

// colourAtMiddle is the colour of a glyph's middle pixel.
func colourAtMiddle(glyph *emojiGlyph) color.NRGBA {
	pixels := glyph.picture.Pixels
	return pixels.NRGBAAt(pixels.Bounds().Dx()/2, pixels.Bounds().Dy()/2)
}

// tableAt is where a font's table of a tag starts, as its directory says: 16-byte records after a
// 12-byte header, each a tag, a checksum, an offset and a length.
func tableAt(test *testing.T, font []byte, tag string) int {
	test.Helper()
	const headerSize, recordSize, offsetInRecord = 12, 16, 8
	for index := range int(binary.BigEndian.Uint16(font[4:])) {
		record := headerSize + recordSize*index
		if string(font[record:record+len(tag)]) == tag {
			return int(binary.BigEndian.Uint32(font[record+offsetInRecord:]))
		}
	}
	test.Fatalf("the font has no %s table", tag)
	return 0
}

// A colour font says how large each emoji is, in its strike's pixels: a broken one may say 255
// pixels in a strike of 8 per em, some 32 ems, which scaled to a large size takes gigabytes. An
// emoji past largestGlyphInEms is not drawn.
func TestAnEmojiFarLargerThanItsSizeIsNotDrawn(test *testing.T) {
	font := colourfonttest.Font(wave)
	const heightAndWidth = 4 // after CBDT's version, the picture's small metrics start
	pictureMetrics := tableAt(test, font, "CBDT") + heightAndWidth
	font[pictureMetrics], font[pictureMetrics+1] = math.MaxUint8, math.MaxUint8
	files := newFontFileEmoji(withFontFolder(test, map[string][]byte{"NotoColorEmoji.ttf": font}).Folders)
	if _, answer := files.emoji(wave, 16); answer != emojiMissing {
		test.Fatalf("an emoji of 32 ems was answered %v, not emojiMissing", answer)
	}
}
