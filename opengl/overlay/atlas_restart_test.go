package overlay

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// zoomedOverlay is a header and a label, the text a zoom redraws at every scale it passes.
func zoomedOverlay() *scene.Overlay {
	overlay := &scene.Overlay{Header: []scene.HeaderLine{{Text: "Harbour"}, {Text: "Tide 3"}}}
	overlay.AddLabel(&scene.Label{Text: "Quay", Badge: "2", Point: graphics.Vector{0, 0, 0, 1}})
	return overlay
}

// A zoom from 1× to 3× draws the overlay's text at about two hundred sizes, each needed for one
// frame only. The atlas keeps what the frame needs, not every size it passed: it no longer grows
// to its largest side (8192, 64 MB, uploaded again at every growth) for two lines and a label.
func TestAZoomKeepsOnlyTheSizesItShowsInTheAtlas(test *testing.T) {
	painter := newTestPainter(test)
	overlay, frame := zoomedOverlay(), testFrame()
	for step := 0; step <= 200; step++ {
		frame.Scale = 1 + float32(step)/100
		painter.Paint(overlay, nil, frame)
	}
	if side := painter.atlas.Size(); side > 1024 {
		test.Errorf("after a zoom from 1x to 3x the atlas is %d pixels a side, want at most 1024", side)
	}
}

// A frame painted on an atlas that started again under it looks as it does on a fresh atlas:
// the same quads on screen, each reading the same coverage.
func TestAFrameAfterTheAtlasStartsAgainLooksAsOnAFreshAtlas(test *testing.T) {
	zoomed, overlay, frame := newTestPainter(test), zoomedOverlay(), testFrame()
	for step := 0; step <= 200; step++ {
		frame.Scale = 1 + float32(step)/100
		zoomed.Paint(overlay, nil, frame)
	}
	fresh := newTestPainter(test)
	want := drawnQuads(fresh, fresh.Paint(overlay, nil, frame))
	if got := drawnQuads(zoomed, zoomed.Paint(overlay, nil, frame)); !slices.Equal(got, want) {
		test.Errorf("after the zoom the frame draws %d quads differently from a fresh atlas's %d", len(got), len(want))
	}
}

// drawnQuad is what a quad shows: where on screen, and how much coverage it reads.
type drawnQuad struct {
	screen   [4]float32
	coverage int
}

// drawnQuads reads each quad's place and the coverage under its atlas rectangle.
func drawnQuads(painter *Painter, quads []Quad) []drawnQuad {
	drawn := make([]drawnQuad, len(quads))
	for index, quad := range quads {
		total := 0
		left, top := int(math.Floor(float64(quad.Atlas[0]))), int(math.Floor(float64(quad.Atlas[1])))
		right, bottom := int(math.Ceil(float64(quad.Atlas[2]))), int(math.Ceil(float64(quad.Atlas[3])))
		for y := top; y < bottom; y++ {
			for x := left; x < right; x++ {
				total += int(painter.atlas.Image.AlphaAt(x, y).A)
			}
		}
		drawn[index] = drawnQuad{screen: quad.Screen, coverage: total}
	}
	return drawn
}

// An atlas that started again holds nothing outside its pictures: the empty margin each picture
// keeps (entryPadding), which smooth sampling reads at its edges, shows nothing of what was there
// before. A zoom from 1x to 3x starts the atlas again many times.
func TestAnAtlasThatStartsAgainHoldsNothingOutsideItsPictures(test *testing.T) {
	painter := newTestPainter(test)
	overlay, frame := zoomedOverlay(), testFrame()
	for step := 0; step <= 200; step++ {
		frame.Scale = 1 + float32(step)/100
		painter.Paint(overlay, nil, frame)
	}
	inside := image.NewAlpha(painter.atlas.Image.Bounds())
	for _, entry := range painter.atlas.entries {
		draw.Draw(inside, entry.Bounds, image.NewUniform(color.Alpha{A: 255}), image.Point{}, draw.Src)
	}
	stray := 0
	for index, coverage := range painter.atlas.Image.Pix {
		if coverage != 0 && inside.Pix[index] == 0 {
			stray++
		}
	}
	if stray != 0 {
		test.Errorf("%d pixels outside every picture still hold coverage", stray)
	}
}
