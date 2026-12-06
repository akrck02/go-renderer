package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// U+FE0E after a character asks for it as text, as U+FE0F asks for it as an emoji: "⚡︎" is the
// font's plain lightning bolt, in the text's colour, though ⚡ alone is an emoji. A label that
// writes it (a symbol in a table, beside text of one colour) must get the outline its font has.
// Measured, it is as wide as that outline, not as the emoji's picture.
func TestACharacterAskedForAsTextKeepsItsOutline(test *testing.T) {
	test.Skip("hunter: U+FE0E is not read, so an emoji by default asked for as text (⚡︎) is still drawn as the colour emoji though the font has its outline (severity 2, pre-existing)")
	const bolt = '⚡'
	width := func(source emojiSource, text string) float32 {
		loaded, err := loadFonts(Fonts{Regular: goRegularDrawing(test, bolt), Folders: []string{}})
		if err != nil {
			test.Fatal(err)
		}
		loaded.emoji = newEmojiFont(source)
		return (&Measurer{fonts: loaded}).MeasureText(text, 16, draw2d.Regular, 1).Width
	}
	outline := width(nil, string(bolt))
	if emoji := width(wideEmoji{}, string(bolt)); emoji == outline {
		test.Fatalf("the emoji and the outline are both %v wide: the test cannot tell them apart", emoji)
	}
	if got := width(wideEmoji{}, string(bolt)+"︎"); got != outline {
		test.Errorf(`"⚡︎" measures %v, the emoji's width; the font's outline is %v`, got, outline)
	}
}

// wideEmoji is a source with a picture of every character, three times as wide as its size, so a
// picture is told from an outline by its width.
type wideEmoji struct{}

func (wideEmoji) emoji(character rune, size int) (*emojiGlyph, bool) {
	glyph, found := (&countingEmoji{}).emoji(0x1f600, size)
	glyph.advance = float32(3 * size)
	return glyph, found
}
