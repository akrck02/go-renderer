package nintendo3ds

import (
	"image"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// newTestFlatPainter is a FlatRenderer's painter with the default fonts.
func newTestFlatPainter(test *testing.T) *overlay.Painter {
	test.Helper()
	painter, err := newFlatPainter(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	return painter
}

// paintList lays a list out on the bottom screen, as FlatRenderer.paintList does.
func paintList(painter *overlay.Painter, list *draw2d.List) {
	painter.Paint(&scene.Overlay{Drawing: list}, nil, overlay.Frame{Width: 320, Height: 240, Scale: 1})
}

// The painter of the 3DS's screens keeps its atlas and pictures within the PICA200's largest
// texture, 1,024 pixels a side: pictures that would grow the image past it (three of 900 × 900)
// find no room, and what does fit stays where the GPU can read it.
func TestTheFlatPainterKeepsItsImagesWithinTheLargestTexture(test *testing.T) {
	const pictureSide = 900
	painter := newTestFlatPainter(test)
	painter.Warn = func(string) {} // atlas-full is expected here
	list := &draw2d.List{}
	for index := range 3 {
		picture := draw2d.NewImage(image.NewNRGBA(image.Rect(0, 0, pictureSide, pictureSide)))
		list.Image(picture, draw2d.Rectangle{X: float32(index * 10), Width: 100, Height: 100}, 0, draw2d.Color{1, 1, 1, 1})
	}
	for size := float32(8); size < 200; size += 4 {
		list.Text("Harbour", 0, size, size, draw2d.Regular, draw2d.Color{1, 1, 1, 1})
	}
	paintList(painter, list)
	if atlas, pictures := painter.Atlas().Size(), painter.Pictures().Size(); atlas > largestTexture || pictures > largestTexture {
		test.Errorf("the atlas is %d and the pictures %d pixels a side, past the largest texture, %d", atlas, pictures, largestTexture)
	}
}

// A list's corners are not drawn again once another list has changed the atlas under them, though
// the atlas kept its size: a layout keyed on the size took it for the same. That change may be
// the atlas emptied to make room (overlay's restartIfFull keeps the size and counts a version),
// and corners kept across it read glyphs that are gone. Keyed on the version, the layout differs.
func TestAListsLayoutChangesWhenAnotherListChangesTheAtlasAtItsSize(test *testing.T) {
	const fingerprint, width, height = 7, 320, 240
	painter := newTestFlatPainter(test)
	first := &draw2d.List{}
	first.Text("Harbour", 10, 20, 12, draw2d.Regular, draw2d.Color{1, 1, 1, 1})
	paintList(painter, first)
	made, size := layoutOf(fingerprint, width, height, painter, 0), painter.Atlas().Size()
	other := &draw2d.List{}
	other.Text("Quay and tide", 0, 100, 30, draw2d.Bold, draw2d.Color{1, 1, 1, 1})
	paintList(painter, other)
	if painter.Atlas().Size() != size {
		test.Fatalf("the atlas grew from %d to %d: the size alone would have told the change", size, painter.Atlas().Size())
	}
	if layoutOf(fingerprint, width, height, painter, 0) == made {
		test.Error("the atlas changed at its size and the first list's layout reads as the same")
	}
}
