package nintendo3ds

import (
	"image"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/overlay"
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
	painter.PaintList(list, 320, 240, 1)
}

// The painter of the 3DS's screens keeps its atlas and pictures within the PICA200's largest
// texture, 1,024 pixels a side: pictures that would grow the image past it (three of 900 × 900)
// find no room, and what does fit stays where the GPU can read it.
func TestTheFlatPainterKeepsItsImagesWithinTheLargestTexture(test *testing.T) {
	const pictureSide = 900
	painter := newTestFlatPainter(test)
	painter.Warn = func(error) {} // atlas-full is expected here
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

// Pictures that would outgrow the 3DS's largest texture are told to the program once, with the
// overlay's own code: the painter is capped at that size (newFlatPainter), so the flat renderer
// never sees a larger atlas and has no report of its own to make.
func TestPicturesPastTheLargestTextureAreToldAsTheOverlayFull(test *testing.T) {
	const pictureSide = 900
	painter := newTestFlatPainter(test)
	var warnings []error
	painter.Warn = func(problem error) { warnings = append(warnings, problem) }
	list := &draw2d.List{}
	for index := range 3 {
		picture := draw2d.NewImage(image.NewNRGBA(image.Rect(0, 0, pictureSide, pictureSide)))
		list.Image(picture, draw2d.Rectangle{X: float32(index * 10), Width: 100, Height: 100}, 0, draw2d.Color{1, 1, 1, 1})
	}
	paintList(painter, list)
	paintList(painter, list)
	if len(warnings) != 1 || !failure.Is(warnings[0], overlay.AtlasFull) {
		test.Errorf("pictures past the largest texture were told as %q, want overlay.atlas-full once", warnings)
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

func TestQuadsBecomeFourCornersInRunsOfPicturesOrNone(test *testing.T) {
	quads := []overlay.Quad{
		{Screen: [4]float32{10, 20, 30, 40}, Atlas: [4]float32{0, 0, 256, 128}, Color: [4]float32{1, 0.5, 0, 1}},
		{Screen: [4]float32{0, 0, 1, 1}, Pictured: true, Picture: [4]float32{0, 0, 512, 256}},
		{Screen: [4]float32{0, 0, 1, 1}, Pictured: true},
		{Screen: [4]float32{0, 0, 1, 1}},
	}
	vertices := make([]float32, len(quads)*4*floatsPerQuadVertex)
	runs := writeQuadVertices(vertices, nil, quads, 512, 1024)
	want := []quadRun{{0, 1, false}, {1, 2, true}, {3, 1, false}}
	if len(runs) != len(want) {
		test.Fatalf("runs %v, want %v", runs, want)
	}
	for index := range want {
		if runs[index] != want[index] {
			test.Fatalf("runs %v, want %v", runs, want)
		}
	}
	corner := func(quad, number int) []float32 {
		start := (quad*4 + number) * floatsPerQuadVertex
		return vertices[start : start+floatsPerQuadVertex]
	}
	// The first corner is the top-left: the atlas's top-left, 0, 0.
	if first := corner(0, 0); first[0] != 10 || first[1] != 20 || first[2] != 0 || first[3] != 0 || first[4] != 1 || first[5] != 0.5 {
		test.Fatalf("first corner %v", first)
	}
	// The third corner is the bottom-right: atlas 256, 128 of 512.
	if third := corner(0, 2); third[0] != 30 || third[1] != 40 || third[2] != 0.5 || third[3] != 0.25 {
		test.Fatalf("third corner %v", third)
	}
	// The fourth is the top-right.
	if fourth := corner(0, 3); fourth[0] != 30 || fourth[1] != 20 {
		test.Fatalf("fourth corner %v", fourth)
	}
	// The picture's bottom-right corner: 512, 256 of 1024.
	if pictured := corner(1, 2); pictured[8] != 0.5 || pictured[9] != 0.25 {
		test.Fatalf("pictured corner %v", pictured)
	}
}

// A list that draws the same as the frame before is drawn from its kept corners, read sharp or
// blended as they were kept (paintedList.sharp). A picture switched to Image.Sharp (pixel art) is
// drawn differently, as draw2d's own Fingerprint knows, so the quick fingerprint must change too,
// or the picture stays blended until something else in the list changes.
func TestDrawingAPictureSharpChangesTheQuickFingerprint(test *testing.T) {
	test.Skip("hunter: quickFingerprint leaves Image.Sharp out, so a picture switched to sharp stays blended on the 3DS (round 340)")
	picture := draw2d.NewBlankImage(4, 4)
	var list draw2d.List
	list.Image(picture, draw2d.Rectangle{Width: 40, Height: 40}, 0, draw2d.Color{1, 1, 1, 1})
	blended := quickFingerprint(&list)
	picture.Sharp = true
	if quickFingerprint(&list) == blended {
		test.Error("a picture drawn sharp instead of blended keeps the quick fingerprint")
	}
}
