package overlay

import (
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// An accent written apart from its letter (decomposed, as macOS writes file names) is one letter
// with the accent above it, as wide as the letter written whole: the Go fonts' combining acute is
// a spacing glyph, so it must be joined to its letter before it is drawn.
func TestADecomposedAccentIsAsWideAsTheLetterWrittenWhole(test *testing.T) {
	test.Skip("hunter: a combining mark is drawn as a glyph of its own: in the Go fonts U+0301 has an advance, so \"cafe\\u0301\" (decomposed, as macOS file names are) shows \"cafe\" and an accent standing beside it, wider than \"café\" (severity 2)")
	painter := newTestPainter(test)
	whole := painter.fonts.textWidth([]rune("café"), textFace, 13)
	decomposed := painter.fonts.textWidth([]rune("café"), textFace, 13)
	if decomposed != whole {
		test.Fatalf("\"cafe\\u0301\" is %d pixels wide, \"café\" %d", decomposed, whole)
	}
}

// A text cut to fit keeps a flag whole or leaves it out: half a flag is a lone letter.
func TestFittingATextNeverCutsAFlagInHalf(test *testing.T) {
	test.Skip("hunter: fitText cuts between any two runes, so a flag (two regional indicators) can be cut in half: seven flags in 30 pixels give a lone regional indicator and an ellipsis (severity 1)")
	painter := newTestPainter(test)
	flags := strings.Repeat("\U0001F1EA\U0001F1F8", 7)
	fitted := painter.fonts.fitText(flags, textFace, 13, 30)
	if regional := len(fitted) - 1; regional%2 != 0 {
		test.Fatalf("the fitted text %q holds %d regional indicators, half a flag", string(fitted), regional)
	}
}

// A long notice (an error that quotes a path, a pasted paragraph) is cut to fit every frame: the
// cut must cost a frame about what a short notice does, not a measure of every shorter text.
func TestALongNoticeIsCutWithoutAGarbageOfShorterCopies(test *testing.T) {
	test.Skip("hunter: fitText tries every shorter length, from the longest, measuring and allocating a copy each time, every frame: a notice of 1 100 characters costs about 100 ms and 4 MB of garbage a frame, against 8 µs for a short one (severity 2)")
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
	fitted := painter.fonts.fitText(strings.Repeat("w", 40), textFace, 13, box)
	if fitted[len(fitted)-1] != '…' || painter.fonts.textWidth(fitted, textFace, 13) > box {
		test.Fatalf("%q does not end in an ellipsis within %d pixels", string(fitted), box)
	}
}
