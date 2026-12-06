package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/internal/colourfont/colourfonttest"
)

const wave = '🌊'

func TestAnEmojiIsMeasuredAndDrawnInItsColours(test *testing.T) {
	fonts := withFontFolder(test, map[string][]byte{"NotoColorEmoji.ttf": colourfonttest.Font(wave)})
	measurer, err := NewMeasurer(fonts)
	if err != nil {
		test.Fatal(err)
	}
	letter := measurer.MeasureText("a", 16, draw2d.Regular, 1).Width
	// the variation selector asking for the picture is not drawn
	if width := measurer.MeasureText("a🌊️", 16, draw2d.Regular, 1).Width; width != letter+18 {
		test.Fatalf("the wave moves the pen 9/8 of an em: %v, want %v", width, letter+18)
	}
	var list draw2d.List
	list.Text("🌊", 10, 30, 16, draw2d.Regular, white)
	quads := paintListIn(test, fonts, &list, 1)
	var pictured []Quad
	for _, quad := range quads {
		if quad.Pictured {
			pictured = append(pictured, quad)
		}
	}
	if bounds := covered(pictured); len(pictured) == 0 || bounds != [4]float32{10, 16, 26, 32} {
		test.Fatalf("a 16-pixel picture from 14 pixels above the baseline: %v", bounds)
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

func TestASelectorAsksForThePictureOverAnOutline(test *testing.T) {
	// a character the Go fonts draw, with a picture in the colour font too
	fonts := withFontFolder(test, map[string][]byte{"NotoColorEmoji.ttf": colourfonttest.Font('©')})
	measurer, err := NewMeasurer(fonts)
	if err != nil {
		test.Fatal(err)
	}
	outline := measurer.MeasureText("©", 16, draw2d.Regular, 1).Width
	if picture := measurer.MeasureText("©️", 16, draw2d.Regular, 1).Width; picture == outline || picture != 18 {
		test.Fatalf("followed by U+FE0F it is the picture: %v, the outline %v", picture, outline)
	}
}
