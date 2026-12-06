package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// measuredAndPainted measures a line and paints it, and gives its width and how many quads it drew.
func measuredAndPainted(test *testing.T, text string) (width float32, quads int) {
	test.Helper()
	measurer, err := NewMeasurer(Fonts{Folders: []string{}})
	if err != nil {
		test.Fatal(err)
	}
	painter, err := NewPainter(Fonts{Folders: []string{}})
	if err != nil {
		test.Fatal(err)
	}
	var list draw2d.List
	list.Text(text, 10, 40, 16, draw2d.Regular, draw2d.Color{1, 1, 1, 1})
	return measurer.MeasureText(text, 16, draw2d.Regular, 1).Width, len(painter.Paint(&scene.Overlay{Drawing: &list}, nil, testFrame()))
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
