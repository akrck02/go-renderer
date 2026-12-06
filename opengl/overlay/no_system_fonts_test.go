package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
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
	test.Skip("hunter: without system fonts a decomposed accent is dropped, so the accent test depends on the fonts installed (round 223)")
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

// An emoji above the largest glyph size is painted as wide as it is measured on a machine with no
// emoji font too, as TestAnEmojiAboveTheLargestGlyphSizeIsDrawn wants where one is installed.
// Without one, a 512 px 😀 is painted 212 pixels wide and measured 284.75.
func TestAHugeEmojiIsPaintedAsMeasuredWithoutSystemFonts(test *testing.T) {
	test.Skip("hunter: without an emoji font a huge emoji is painted narrower than measured, so the giant-text test depends on the fonts installed (round 223)")
	fonts := fontlessFonts(test)
	painter, err := NewPainter(fonts)
	if err != nil {
		test.Fatal(err)
	}
	measurer, err := NewMeasurer(fonts)
	if err != nil {
		test.Fatal(err)
	}
	const slack = 2 // pixels, as the original test allows
	for _, size := range []float32{257, 512, 1024} {
		list := &draw2d.List{}
		list.Text("😀", 10, 1100, size, draw2d.Regular, white)
		quads := painter.Paint(&scene.Overlay{Drawing: list}, nil, Frame{Width: 3000, Height: 1400, Scale: 1})
		measured := measurer.MeasureText("😀", size, draw2d.Regular, 1).Width
		if len(quads) != 1 {
			test.Errorf("a %v px emoji drew %d quads", size, len(quads))
			continue
		}
		if painted := quads[0].Screen[2] - quads[0].Screen[0]; abs(painted-measured) > slack {
			test.Errorf("a %v px emoji is painted %v wide and measured %v", size, painted, measured)
		}
	}
}
