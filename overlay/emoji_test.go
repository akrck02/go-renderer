package overlay

import (
	"image"
	"sync"
	"testing"
	"unicode"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/overlay/internal/colourfont/colourfonttest"
	"github.com/akrck02/go-renderer/scene"
)

// countingEmoji is a source with a square picture of every emoji, which counts what it is asked.
type countingEmoji struct {
	made int
}

// emoji makes a square picture of an emoji-first character, as wide as its size, and counts it.
func (source *countingEmoji) emoji(character rune, size int) (*emojiGlyph, emojiAnswer) {
	if !emojiFirst(character) {
		return nil, emojiMissing
	}
	source.made++
	picture := draw2d.NewImage(image.NewNRGBA(image.Rect(0, 0, size, size)))
	return &emojiGlyph{picture: picture, top: float32(size), advance: float32(size), pixelWidth: size, pixelHeight: size}, emojiFound
}

// Making an emoji means drawing or decoding a picture: each must be made once per size, not in
// every frame that shows it.
func TestAnEmojiIsMadeOncePerSize(test *testing.T) {
	source := &countingEmoji{}
	emoji := newEmojiFont(source)
	for range 3 {
		if _, found := emoji.glyph(wave, 16); !found {
			test.Fatal("the source has the wave")
		}
	}
	if _, found := emoji.glyph(wave, 32); !found {
		test.Fatal("the source has the wave at every size")
	}
	if source.made != 2 {
		test.Fatalf("the wave was made %d times for two sizes", source.made)
	}
	if _, found := emoji.glyph('a', 16); found {
		test.Fatal("a letter is no emoji")
	}
}

// Measurers and painters on several goroutines share one emoji font (the system's): asked for the
// same emoji at once, it still makes each once per size, and hands every caller the same picture.
// Run under -race, this also shows the source is only ever called with the font's lock held.
func TestEmojiAskedForOnSeveralGoroutinesAreMadeOncePerSize(test *testing.T) {
	const goroutines, sizes = 8, 4
	source := &countingEmoji{}
	emoji := newEmojiFont(source)
	pictures := make([][sizes]*emojiGlyph, goroutines)
	var waiting sync.WaitGroup
	for index := range goroutines {
		waiting.Go(func() {
			for size := range sizes {
				pictures[index][size], _ = emoji.glyph(wave, 16+size) // found is checked below, by the picture
			}
		})
	}
	waiting.Wait()
	if source.made != sizes {
		test.Fatalf("%d goroutines asking for the wave at %d sizes made it %d times", goroutines, sizes, source.made)
	}
	for index := range goroutines {
		if pictures[index] != pictures[0] || pictures[index][0] == nil {
			test.Fatalf("goroutine %d was handed other pictures (%v) than the first (%v)", index, pictures[index], pictures[0])
		}
	}
}

// Without a source, nothing is an emoji, and nothing fails: the text keeps its question marks.
func TestWithoutASourceNoCharacterIsAnEmoji(test *testing.T) {
	if _, found := newEmojiFont(nil).glyph(wave, 16); found {
		test.Fatal("an emoji was found with nowhere to look")
	}
}

// A text is laid out from its measure, so an emoji must be measured as wide as it is drawn: a line
// with one would otherwise wrap, centre or end with an ellipsis in the wrong place.
func TestATextWithAnEmojiIsAsWideAsItsParts(test *testing.T) {
	loaded, err := loadFonts(withBuiltInFonts(test, Fonts{Folders: []string{}}))
	if err != nil {
		test.Fatal(err)
	}
	loaded.emoji = newEmojiFont(&countingEmoji{})
	measurer := &Measurer{fonts: loaded}
	width := func(text string) float32 { return measurer.MeasureText(text, 16, draw2d.Regular, 1).Width }
	const emojiAdvance = 16 // the counting source's emoji are as wide as their size
	if whole, parts := width("a😀b"), width("a")+emojiAdvance+width("b"); whole != parts {
		test.Fatalf(`"a😀b" measures %v, its parts %v`, whole, parts)
	}
}

func TestTextOnTheDrawingShowsItsEmojiInColour(test *testing.T) {
	painter := emojiPainter(test)
	var list draw2d.List
	list.Text("Sea 🌊", 10, 30, 16, draw2d.Regular, draw2d.MustHex("#ffffff"))
	if count := picturedQuads(painter.paint(&scene.Overlay{Drawing: &list}, nil, testFrame())); count != 1 {
		test.Fatalf("the wave drew %d pictures, wanted 1", count)
	}
}

// measuredAndPainted measures a line and paints it, and gives its width and how many quads it drew.
func measuredAndPainted(test *testing.T, text string) (width float32, quads int) {
	test.Helper()
	measurer, err := NewMeasurer(withBuiltInFonts(test, Fonts{Folders: []string{}}))
	if err != nil {
		test.Fatal(err)
	}
	painter, err := NewPainter(withBuiltInFonts(test, Fonts{Folders: []string{}}))
	if err != nil {
		test.Fatal(err)
	}
	var list draw2d.List
	list.Text(text, 10, 40, 16, draw2d.Regular, draw2d.Color{1, 1, 1, 1})
	return measurer.MeasureText(text, 16, draw2d.Regular, 1).Width, len(painter.paint(&scene.Overlay{Drawing: &list}, nil, testFrame()))
}

// A tab or a line break inside a line (a log line, a pasted cell) is a space between the words,
// as a canvas's fillText draws it, not a box or a question mark.
func TestATabOrALineBreakInALineIsDrawnAsASpace(test *testing.T) {
	spaced, spacedQuads := measuredAndPainted(test, "a b")
	for _, text := range []string{"a\tb", "a\nb", "a\rb", "a\u2028b"} {
		if width, quads := measuredAndPainted(test, text); width != spaced || quads != spacedQuads {
			test.Errorf("%q is %v wide in %d quads, want a space's %v in %d", text, width, quads, spaced, spacedQuads)
		}
	}
}

// Control characters, a byte order mark and the invisible marks of breaking and direction, left in
// a text from a file or a terminal, draw nothing and take no room, as in a browser.
func TestAControlCharacterOrAByteOrderMarkDrawsNothing(test *testing.T) {
	plain, plainQuads := measuredAndPainted(test, "ab")
	for _, text := range []string{"a\x1bb", "a\x7fb", "a\u0090b", "a\ufeffb", "a\u200eb", "a\u202eb", "a\u2060b"} {
		if width, quads := measuredAndPainted(test, text); width != plain || quads != plainQuads {
			test.Errorf("%q is %v wide in %d quads, want %v in %d as without it", text, width, quads, plain, plainQuads)
		}
	}
}

// paintedLine paints one line of text at 20 px and gives its quads.
func paintedLine(test *testing.T, text string) []Quad {
	test.Helper()
	list := &draw2d.List{}
	list.Text(text, 100, 100, 20, draw2d.Regular, white)
	return paintList(test, list, 1)
}

// A soft hyphen (U+00AD) shows only where a line breaks at it, and a label's line never breaks:
// "a­b" looks like "ab". It is drawn as a hyphen, so a word with its syllables marked for
// hyphenation shows dashes inside it.
func TestASoftHyphenInALineDrawsNothing(test *testing.T) {
	with, without := paintedLine(test, "a­b"), paintedLine(test, "ab")
	if len(with) != len(without) || covered(with) != covered(without) {
		test.Errorf("with a soft hyphen: %d quads over %v; without: %d over %v", len(with), covered(with), len(without), covered(without))
	}
}

// England's flag is a black flag followed by tag characters (U+E0067 … U+E007F), which never show
// on their own: a font without the flag draws the black flag, as browsers do. Each tag is drawn
// as a question mark, six of them after the flag.
func TestTagCharactersAfterAFlagDrawNothing(test *testing.T) {
	england := paintedLine(test, "🏴\U000E0067\U000E0062\U000E0065\U000E006E\U000E0067\U000E007F")
	flag := paintedLine(test, "🏴")
	if len(england) != len(flag) || covered(england) != covered(flag) {
		test.Errorf("England's flag: %d quads over %v; the black flag alone: %d over %v", len(england), covered(england), len(flag), covered(flag))
	}
}

// invisible skips Unicode's tables below a first code point; no variation selector or joiner may
// lie below it, or it would be drawn as a letter of its own (invisible checks the soft hyphen, the
// one character there that draws nothing, by itself). grapheme.IsMark has its own test.
func TestNoInvisibleCharacterLiesBeforeTheFastPath(test *testing.T) {
	for character := rune(0); character < firstVariationSelector; character++ {
		if character != softHyphen && (character == zeroWidthJoiner || unicode.Is(unicode.Variation_Selector, character)) {
			test.Fatalf("U+%04X draws nothing, before firstVariationSelector", character)
		}
	}
}

// U+FE0E after a character asks for it as text, as U+FE0F asks for it as an emoji: "⚡︎" is the
// font's plain lightning bolt, in the text's colour, though ⚡ alone is an emoji. A label that
// writes it (a symbol in a table, beside text of one colour) must get the outline its font has.
// Measured, it is as wide as that outline, not as the emoji's picture.
func TestACharacterAskedForAsTextKeepsItsOutline(test *testing.T) {
	const bolt = '⚡'
	width := func(source emojiSource, text string) float32 {
		loaded, err := loadFonts(withBuiltInFonts(test, Fonts{Regular: goRegularDrawing(test, bolt), Folders: []string{}}))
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

// emoji gives the counting source's picture, made three times as wide.
func (wideEmoji) emoji(character rune, size int) (*emojiGlyph, emojiAnswer) {
	glyph, answer := (&countingEmoji{}).emoji(0x1f600, size)
	glyph.advance = float32(3 * size)
	return glyph, answer
}

// Unicode marks some characters as emoji by default (Emoji_Presentation): ✅, ⭐, ⚡, ⚽, ❌.
// A browser draws them in colour even when the text's font has an outline of them, as it does the
// faces and pictographs; a font with a plain check mark must not turn a green ✅ into a black one.
func TestACharacterThatIsAnEmojiByDefaultIsDrawnInColour(test *testing.T) {
	for _, character := range []rune{'✅', '⭐', '⚡', '⚽', '❌'} {
		loaded, err := loadFonts(withBuiltInFonts(test, Fonts{Regular: goRegularDrawing(test, character), Folders: []string{}}))
		if err != nil {
			test.Fatal(err)
		}
		if _, drawn := loaded.face(regularFace, 16).GlyphAdvance(character); !drawn {
			test.Fatalf("the text's font was not given an outline of %c", character)
		}
		loaded.emoji = newEmojiFont(everyEmoji{})
		if _, coloured := loaded.colourFor(regularFace, 16, character, presentedByDefault); !coloured {
			test.Errorf("%c (U+%04X) is drawn from the text's outline, not as a colour emoji", character, character)
		}
	}
}

// everyEmoji is a source with a picture of every character, so only colourFor decides.
type everyEmoji struct{}

// emoji gives a face's picture for whatever character is asked.
func (everyEmoji) emoji(character rune, size int) (*emojiGlyph, emojiAnswer) {
	return (&countingEmoji{}).emoji(0x1f600, size)
}

// wave is an emoji the test colour fonts draw.
const wave = '🌊'

func TestAnEmojiIsMeasuredAndDrawnInItsColours(test *testing.T) {
	fonts := withFontFolder(test, map[string][]byte{"NotoColorEmoji.ttf": colourfonttest.Font(wave)})
	measurer, err := NewMeasurer(withBuiltInFonts(test, fonts))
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

func TestASelectorAsksForThePictureOverAnOutline(test *testing.T) {
	// a character the Go fonts draw, with a picture in the colour font too
	fonts := withFontFolder(test, map[string][]byte{"NotoColorEmoji.ttf": colourfonttest.Font('©')})
	measurer, err := NewMeasurer(withBuiltInFonts(test, fonts))
	if err != nil {
		test.Fatal(err)
	}
	outline := measurer.MeasureText("©", 16, draw2d.Regular, 1).Width
	if picture := measurer.MeasureText("©️", 16, draw2d.Regular, 1).Width; picture == outline || picture != 18 {
		test.Fatalf("followed by U+FE0F it is the picture: %v, the outline %v", picture, outline)
	}
}

// Only the characters Unicode makes emoji by default come first as colour pictures, as a browser
// draws them: ✅, ⭐, ❌ and a face do; ☺ and ✔, though they lie among the emoji, keep the font's
// outline, as do letters.
func TestOnlyEmojiByDefaultComeBeforeAFontsOutline(test *testing.T) {
	for character, first := range map[rune]bool{'✅': true, '⭐': true, '❌': true, '😀': true,
		'☺': false, '✔': false, 'A': false, 'é': false} {
		if emojiFirst(character) != first {
			test.Errorf("%q (U+%04X) comes first as an emoji: %v, want %v", character, character, !first, first)
		}
	}
}
