package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// Hunter q, round 44: the common characters' quarter of the atlas, with several sizes and faces.

// Titles in several faces and sizes, and body text, on a 2,048 device all draw every character
// they would draw on an unlimited one: the common characters of the first size take their
// quarter, and the next sizes draw only what they ask for.
func TestTitlesInSeveralFacesAndSizesAreDrawnWhole(test *testing.T) {
	var list draw2d.List
	list.Text("Café 10 €", 0, 220, 200, draw2d.Regular, white)
	list.Text("Zürich → Köln", 0, 400, 150, draw2d.Bold, white)
	list.Text("Ærøskøbing", 0, 520, 100, draw2d.Medium, white)
	list.Text("½ · ¾ · ±", 0, 600, 80, draw2d.Mono, white)
	list.Text("The harbour opens at nine.", 0, 640, 18, draw2d.Regular, white)
	unlimited, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	want := textQuads(test, unlimited, &list)
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	var warnings []string
	painter.Warn = func(message string) { warnings = append(warnings, message) }
	painter.SetLargestTextureSide(2048)
	for frame := range 2 {
		if drawn := textQuads(test, painter, &list); drawn != want || len(warnings) != 0 {
			test.Fatalf("frame %d drew %d quads on a 2,048 atlas, %d without a limit; warned %q", frame, drawn, want, warnings)
		}
	}
}
