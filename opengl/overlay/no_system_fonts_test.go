package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// Hunter q, round 223: the overlay's tests leave Fonts.Folders empty, so they draw with whatever
// fonts the machine has installed. These run the same checks on a machine with none, an empty
// folder, which is what a bare CI runner or a container has; on this machine, with DejaVu and an
// emoji font installed, the original tests pass.

// fontlessFonts are the program's own fonts with no system fonts to fall back on.
func fontlessFonts(test *testing.T) Fonts {
	return Fonts{Folders: []string{test.TempDir()}}
}

// An accent written apart from its letter is drawn over it with the Go fonts alone: they hold
// «é» whole. Without a system font to draw the combining acute with, "é" draws a bare «e»
// and the accent is lost, and TestADecomposedAccentIsDrawnOverItsLetter fails.
func TestADecomposedAccentIsDrawnWithoutSystemFonts(test *testing.T) {
	painter, err := NewPainter(fontlessFonts(test))
	if err != nil {
		test.Fatal(err)
	}
	decomposed, whole := &draw2d.List{}, &draw2d.List{}
	decomposed.Text("é", 10, 20, 13, draw2d.Regular, white)
	whole.Text("é", 10, 20, 13, draw2d.Regular, white)
	bare := &draw2d.List{}
	bare.Text("e", 10, 20, 13, draw2d.Regular, white)
	drawn := paintFrame(painter, decomposed)
	if inkTop(drawn) >= inkTop(paintFrame(painter, bare)) {
		test.Fatalf("\"e\\u0301\" drew %d quads reaching y %v, no higher than a bare «e»: the accent is lost (whole «é» reaches %v)",
			len(drawn), inkTop(drawn), inkTop(paintFrame(painter, whole)))
	}
}

// inkTop is the highest point the quads reach, in screen pixels (y grows downwards).
func inkTop(quads []Quad) float32 {
	top := float32(1e9)
	for _, quad := range quads {
		top = min(top, quad.Screen[1])
	}
	return top
}

// An emoji above the largest glyph size, on a machine with no emoji font, is drawn as the question
// mark it is measured as: the letter after it starts where it would after a «?», at every size.
// (Its quad is the question mark's ink, narrower than its advance; only a colour emoji's picture
// fills its advance, as TestAnEmojiAboveTheLargestGlyphSizeIsDrawn checks where one is installed.)
func TestAHugeEmojiIsPaintedAsMeasuredWithoutSystemFonts(test *testing.T) {
	fonts := fontlessFonts(test)
	painter, err := NewPainter(fonts)
	if err != nil {
		test.Fatal(err)
	}
	measurer, err := NewMeasurer(fonts)
	if err != nil {
		test.Fatal(err)
	}
	for _, size := range []float32{257, 512, 1024} {
		emoji, question := paintAt(painter, "😀I", size), paintAt(painter, "?I", size)
		if len(emoji) != 2 || len(question) != 2 {
			test.Errorf("at %v px «😀I» drew %d quads and «?I» %d, want 2 each", size, len(emoji), len(question))
			continue
		}
		if emoji[1].Screen != question[1].Screen {
			test.Errorf("at %v px the letter after the emoji is at %v, after a «?» at %v", size, emoji[1].Screen, question[1].Screen)
		}
		measured, asQuestion := measurer.MeasureText("😀", size, draw2d.Regular, 1).Width, measurer.MeasureText("?", size, draw2d.Regular, 1).Width
		if measured != asQuestion {
			test.Errorf("at %v px the emoji is measured %v wide, the «?» it is drawn as %v", size, measured, asQuestion)
		}
	}
}
