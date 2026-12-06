package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// glyphsDrawn counts the glyphs the atlas holds of a face at a size.
func glyphsDrawn(atlas *Atlas, name faceName, size int) int {
	count := 0
	for key := range atlas.entries {
		if key.kind == glyphEntry && key.face == name && key.size == size {
			count++
		}
	}
	return count
}

// A text drawn at a new size draws only the characters it writes into the atlas. A pinch or a
// zoom passes through a new size at nearly every frame: drawing the two hundred common characters
// of each, as the overlay once did, cost a frame twelve times its time and doubled the atlas.
func TestANewTextSizeDrawsOnlyTheCharactersItWrites(test *testing.T) {
	painter := newTestPainter(test)
	var list draw2d.List
	list.Text("Quay", 10, 40, 17, draw2d.Regular, draw2d.Color{1, 1, 1, 1})
	painter.Paint(&scene.Overlay{Drawing: &list}, nil, testFrame())
	if drawn := glyphsDrawn(painter.atlas, regularFace, 17); drawn != len("Quay") {
		test.Errorf("a text of four letters drew %d glyphs at its size, want 4", drawn)
	}
}
