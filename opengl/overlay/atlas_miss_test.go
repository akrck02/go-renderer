package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 46: the atlas's single lookup when a picture does not fit, and keys that share
// their numbers.

// A glyph too large for the device's atlas is drawn once, found missing, and remembered: later
// frames neither draw it again nor warn again, and the frame allocates nothing for it.
func TestAGlyphThatCannotFitIsTriedOnceAndRemembered(test *testing.T) {
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	var warnings []string
	painter.Warn = func(message string) { warnings = append(warnings, message) }
	painter.SetLargestTextureSide(64)
	var list draw2d.List
	list.Text("W", 0, 150, 120, draw2d.Bold, white)
	overlay, frame := &scene.Overlay{Drawing: &list}, Frame{Width: 800, Height: 600}
	painter.Paint(overlay, nil, frame)
	painter.Paint(overlay, nil, frame)
	if allocations := testing.AllocsPerRun(10, func() { painter.Paint(overlay, nil, frame) }); allocations != 0 {
		test.Errorf("a frame with a glyph that never fits allocated %v times", allocations)
	}
	if len(warnings) != 1 || textQuads(test, painter, &list) != 0 {
		test.Errorf("warned %q; the glyph that does not fit must draw nothing and warn once", warnings)
	}
}

// A disc, a ring, a shadow and a glyph given the same numbers are four pictures, each its own
// shape: the key's kind keeps them apart.
func TestShapesAndAGlyphWithTheSameNumbersAreDifferentPictures(test *testing.T) {
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	atlas := painter.atlas
	const number = 12
	entries := []Entry{atlas.disc(number), atlas.ring(number, 0), atlas.shadow(number, 0),
		atlas.glyph(painter.fonts, textFace, number, rune(0))}
	entries = append(entries, atlas.ring(number, number), atlas.glyph(painter.fonts, textFace, number, 'A'))
	for first := range entries {
		for second := first + 1; second < len(entries); second++ {
			if !entries[first].Bounds.Empty() && entries[first].Bounds == entries[second].Bounds {
				test.Errorf("pictures %d and %d share their place in the atlas, %v", first, second, entries[first].Bounds)
			}
		}
	}
	if len(atlas.entries) < len(entries) {
		test.Errorf("%d pictures asked for, %d kept", len(entries), len(atlas.entries))
	}
}
