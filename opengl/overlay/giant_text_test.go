package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 76: text above largestGlyphSize, drawn at it and stretched.

// paintedHeadline paints a line at a size on a frame large enough to hold it, and gives its quads.
func paintedHeadline(test *testing.T, text string, size float32) []Quad {
	test.Helper()
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	return paintAt(painter, text, size)
}

// paintAt paints a text at a size on a frame large enough for it, and returns its quads.
func paintAt(painter *Painter, text string, size float32) []Quad {
	list := &draw2d.List{}
	list.Text(text, 10, 1100, size, draw2d.Regular, white)
	return painter.Paint(&scene.Overlay{Drawing: list}, nil, Frame{Width: 3000, Height: 1400, Scale: 1})
}

// An emoji in a headline above 256 pixels is drawn, stretched as the letters are, as wide as it is
// measured: a 512-pixel 😀 is about 639 pixels wide. It was drawn before huge text was stretched;
// now it measures its width and draws nothing. It needs an installed colour emoji font, whose
// picture fills its advance; without one the emoji is a question mark
// (TestAHugeEmojiIsPaintedAsMeasuredWithoutSystemFonts).
func TestAnEmojiAboveTheLargestGlyphSizeIsDrawn(test *testing.T) {
	measurer, err := NewMeasurer(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	if _, coloured := measurer.fonts.colourFor(textFace, largestGlyphSize, grinningFace, presentedAsEmoji); !coloured {
		test.Skip("no installed colour emoji font draws 😀")
	}
	for _, size := range []float32{257, 512, 1024} {
		quads := paintedHeadline(test, "😀", size)
		measured := measurer.MeasureText("😀", size, draw2d.Regular, 1).Width
		if len(quads) != 1 {
			test.Errorf("a %v px emoji drew %d quads", size, len(quads))
			continue
		}
		if painted := quads[0].Screen[2] - quads[0].Screen[0]; abs(painted-measured) > 2 {
			test.Errorf("a %v px emoji is painted %v wide and measured %v", size, painted, measured)
		}
	}
}

// grinningFace is 😀, an emoji every colour emoji font has.
const grinningFace = 0x1F600

// Letters and marks above 256 pixels are painted as wide as they are measured, give or take their
// side bearings as at 256: the ratio of painted to measured width stays the same.
func TestStretchedLettersAndMarksKeepTheirMeasure(test *testing.T) {
	measurer, err := NewMeasurer(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	for _, text := range []string{"Hi", "éa", "AV"} {
		bounds := covered(paintedHeadline(test, text, 256))
		atLargest := (bounds[2] - bounds[0]) / measurer.MeasureText(text, 256, draw2d.Regular, 1).Width
		for _, size := range []float32{257, 512, 1024} {
			bounds := covered(paintedHeadline(test, text, size))
			ratio := (bounds[2] - bounds[0]) / measurer.MeasureText(text, size, draw2d.Regular, 1).Width
			if abs(ratio-atLargest) > 0.01 {
				test.Errorf("%q at %v px is painted %.3f of its measure; at 256 px, %.3f", text, size, ratio, atLargest)
			}
		}
	}
}
