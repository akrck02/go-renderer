package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// Hunter q, round 74: lines of text with characters that draw nothing, and sizes no one means.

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
	test.Skip("hunter: a soft hyphen is drawn as a visible hyphen inside the word (severity 2, pre-existing)")
	with, without := paintedLine(test, "a­b"), paintedLine(test, "ab")
	if len(with) != len(without) || covered(with) != covered(without) {
		test.Errorf("with a soft hyphen: %d quads over %v; without: %d over %v", len(with), covered(with), len(without), covered(without))
	}
}

// England's flag is a black flag followed by tag characters (U+E0067 … U+E007F), which never show
// on their own: a font without the flag draws the black flag, as browsers do. Each tag is drawn
// as a question mark, six of them after the flag.
func TestTagCharactersAfterAFlagDrawNothing(test *testing.T) {
	test.Skip("hunter: the tag characters of England's flag are drawn as six question marks after the black flag (severity 2, pre-existing)")
	england := paintedLine(test, "🏴\U000E0067\U000E0062\U000E0065\U000E006E\U000E0067\U000E007F")
	flag := paintedLine(test, "🏴")
	if len(england) != len(flag) || covered(england) != covered(flag) {
		test.Errorf("England's flag: %d quads over %v; the black flag alone: %d over %v", len(england), covered(england), len(flag), covered(flag))
	}
}

// A line at size 0 paints nothing, so it measures nothing: a layout that places it after other
// text must not leave a gap for it.
func TestTextOfSizeZeroMeasuresNothing(test *testing.T) {
	test.Skip("hunter: text of size 0 paints nothing but measures about a pixel wide and a pixel tall (severity 1, pre-existing)")
	measurer, err := NewMeasurer(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	if painted := paintedLineOfSize(test, 0); len(painted) != 0 {
		test.Fatalf("size 0 painted %d quads", len(painted))
	}
	if metrics := measurer.MeasureText("Hi", 0, draw2d.Regular, 1); metrics.Width != 0 || metrics.Height() != 0 {
		test.Errorf("size 0 measures %+v", metrics)
	}
}

// paintedLineOfSize paints "Hi" at a size and gives its quads.
func paintedLineOfSize(test *testing.T, size float32) []Quad {
	test.Helper()
	list := &draw2d.List{}
	list.Text("Hi", 100, 100, size, draw2d.Regular, white)
	return paintList(test, list, 1)
}

// A very large size measures a large line, not a negative one: at a million pixels the font's
// fixed-point numbers (26.6, 32 bits) overflow, and the width and ascent come out negative.
// Painting it allocates about 22 GB over a minute before the atlas refuses it.
func TestAHugeSizeMeasuresALargeLineNotANegativeOne(test *testing.T) {
	test.Skip("hunter: text of size 1e6 measures a negative width and ascent; painting it allocates about 22 GB first (severity 1, pre-existing)")
	measurer, err := NewMeasurer(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	if metrics := measurer.MeasureText("Hi", 1e6, draw2d.Regular, 1); metrics.Width <= 0 || metrics.Ascent <= 0 {
		test.Errorf("size 1e6 measures %+v", metrics)
	}
}
