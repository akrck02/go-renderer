package overlay

import (
	"math"
	"strings"
	"testing"
	"unicode"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// An accent written apart from its letter (decomposed, as macOS writes file names) is one letter
// with the accent above it, as wide as the letter written whole: the Go fonts' combining acute is
// a spacing glyph, so it must be joined to its letter before it is drawn.
func TestADecomposedAccentIsAsWideAsTheLetterWrittenWhole(test *testing.T) {
	painter := newTestPainter(test)
	whole := painter.fonts.textWidth([]rune("café"), textFace, 13)
	decomposed := painter.fonts.textWidth([]rune("café"), textFace, 13)
	if decomposed != whole {
		test.Fatalf("\"cafe\\u0301\" is %d pixels wide, \"café\" %d", decomposed, whole)
	}
}

// An accent written apart from a letter Unicode has no character for with it («x» and an acute)
// is drawn over its letter, not beside it. The Go fonts have no combining acute, so this needs a
// system font that has one; a letter that has a character with its accent («é») is drawn whole
// (TestADecomposedAccentIsDrawnWithoutSystemFonts).
func TestADecomposedAccentIsDrawnOverItsLetter(test *testing.T) {
	painter := newTestPainter(test)
	if !painter.fonts.hasGlyph(textFace, 13, combiningAcute) {
		test.Skip("no installed font has a combining acute to draw over a letter")
	}
	list := &draw2d.List{}
	list.Text("x\u0301", 10, 20, 13, draw2d.Regular, white)
	quads := paintFrame(painter, list)
	if len(quads) != 2 {
		test.Fatalf("\"x\" and its accent drew %d quads, want 2", len(quads))
	}
	letter, accent := quads[0].Screen, quads[1].Screen
	const slack = 1 // pixels: the accent's ink is rounded to whole pixels on its own
	if accent[0] < letter[0]-slack || accent[2] > letter[2]+slack {
		test.Fatalf("the accent spans %v..%v, outside its letter's %v..%v", accent[0], accent[2], letter[0], letter[2])
	}
}

// combiningAcute is U+0301, an acute accent written apart from its letter.
const combiningAcute = 0x0301

// A text cut to fit keeps a flag whole or leaves it out: half a flag is a lone letter.
func TestFittingATextNeverCutsAFlagInHalf(test *testing.T) {
	painter := newTestPainter(test)
	flags := strings.Repeat("\U0001F1EA\U0001F1F8", 7)
	fitted, _ := painter.fonts.fitText(nil, flags, textFace, 13, 30)
	if regional := len(fitted) - 1; regional%2 != 0 {
		test.Fatalf("the fitted text %q holds %d regional indicators, half a flag", string(fitted), regional)
	}
}

// A long notice (an error that quotes a path, a pasted paragraph) is cut to fit every frame: the
// cut must cost a frame about what a short notice does, not a measure of every shorter text.
func TestALongNoticeIsCutWithoutAGarbageOfShorterCopies(test *testing.T) {
	painter := newTestPainter(test)
	long := &scene.Overlay{Notices: []scene.Notice{{Text: strings.Repeat("abcdefghij ", 100)}}}
	frame := Frame{Width: 800, Height: 600, Scale: 1}
	painter.Paint(long, nil, frame)
	const fewAllocations = 10
	if allocations := testing.AllocsPerRun(2, func() { painter.Paint(long, nil, frame) }); allocations > fewAllocations {
		test.Fatalf("a frame with a long notice allocates %v times", allocations)
	}
}

// An empty text draws nothing, and an empty notice makes no pill.
func TestAnEmptyTextDrawsNothing(test *testing.T) {
	painter := newTestPainter(test)
	list := &draw2d.List{}
	list.Text("", 10, 20, 13, draw2d.Regular, white)
	if quads := paintFrame(painter, list); len(quads) != 0 {
		test.Fatalf("an empty text drew %d quads", len(quads))
	}
	notice := &scene.Overlay{Notices: []scene.Notice{{}}}
	if quads := painter.Paint(notice, nil, Frame{Width: 800, Height: 600, Scale: 1}); len(quads) != 0 {
		test.Fatalf("an empty notice drew %d quads", len(quads))
	}
}

// A single word longer than its box is cut with an ellipsis that fits the box.
func TestAWordLongerThanItsBoxEndsInAnEllipsisThatFits(test *testing.T) {
	painter := newTestPainter(test)
	const box = 60
	fitted, _ := painter.fonts.fitText(nil, strings.Repeat("w", 40), textFace, 13, box)
	if fitted[len(fitted)-1] != '…' || painter.fonts.textWidth(fitted, textFace, 13) > box {
		test.Fatalf("%q does not end in an ellipsis within %d pixels", string(fitted), box)
	}
}

// A family emoji (people joined by zero-width joiners) is kept whole or left out, never cut at
// a joiner.
func TestFittingATextKeepsAJoinedEmojiWhole(test *testing.T) {
	painter := newTestPainter(test)
	family := "👩‍👩‍👧"
	for _, box := range []int{30, 60, 70, 120} {
		cut, _ := painter.fonts.fitText(nil, strings.Repeat(family, 3), textFace, 13, box)
		fitted := string(cut)
		kept := strings.TrimSuffix(fitted, "…")
		if strings.ReplaceAll(kept, family, "") != "" {
			test.Errorf("in %d pixels: %q cuts a family", box, fitted)
		}
	}
}

// A cut never leaves an accent written apart without its letter, nor a letter without its accent.
func TestFittingATextKeepsALetterWithItsAccent(test *testing.T) {
	painter := newTestPainter(test)
	text := strings.Repeat("é", 30)
	for box := 20; box <= 80; box += 3 {
		fitted, _ := painter.fonts.fitText(nil, text, textFace, 13, box)
		kept := fitted[:len(fitted)-1]
		if len(kept)%2 != 0 {
			test.Errorf("in %d pixels the cut left %q", box, string(fitted))
		}
	}
}

// Labels are fitted every frame, so fitting a text into the slice of the frame before allocates
// nothing.
func TestFittingATextAgainIntoTheSameSliceAllocatesNothing(test *testing.T) {
	painter := newTestPainter(test)
	text := strings.Repeat("abcdefghij ", 100)
	fitted, _ := painter.fonts.fitText(nil, text, textFace, 13, 420)
	if allocations := testing.AllocsPerRun(10, func() { fitted, _ = painter.fonts.fitText(fitted[:0], text, textFace, 13, 420) }); allocations != 0 {
		test.Fatalf("fitting a long text again allocated %v times", allocations)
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

// The width fitText gives back is the width the fitted text is drawn at, whether it was cut or
// not: a pill is sized by it without measuring the text again.
func TestFittingATextGivesTheWidthOfWhatItKept(test *testing.T) {
	painter := newTestPainter(test)
	for _, text := range []string{"North Point", strings.Repeat("w", 40), "AVATAR To"} {
		fitted, width := painter.fonts.fitText(nil, text, textFace, 13, 60)
		if drawn := painter.fonts.lineWidth(fitted, textFace, 13); width != drawn {
			test.Errorf("%q: fitting gave %v pixels, the line is %v", string(fitted), width, drawn)
		}
	}
}

// textWidth is a line's width in whole pixels, rounded up as a pill is sized.
func (loaded *fonts) textWidth(text []rune, name faceName, size int) int {
	return int(math.Ceil(float64(loaded.lineWidth(text, name, size))))
}
