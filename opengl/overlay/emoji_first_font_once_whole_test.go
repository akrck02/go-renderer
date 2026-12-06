package overlay

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/akrck02/go-renderer/internal/colourfont/colourfonttest"
)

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
	test.Skip("hunter: fontFileEmoji keeps decoded PNGs by character alone, so once the whole emoji font is read after being half written, a flag at a new size takes its metrics from the whole font and its picture from the flags font decoded before (severity 2, regression c3b2028)")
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
