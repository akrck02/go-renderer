package overlay

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/akrck02/go-renderer/draw2d"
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
	if side := painter.atlas.Size(); side > 512 {
		test.Errorf("after a zoom from 1x to 3x the atlas is %d pixels a side, want at most 512", side)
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

// wordyOverlay is a drawing of lines of text with many different letters, so two sizes of it
// fill an atlas that one size fits in.
func wordyOverlay(lines int) *scene.Overlay {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789áéíóúàèìòùâêîôûäëïöüñçÁÉÍÓÚÑÇ"
	drawing := &draw2d.List{}
	for line := range lines {
		drawing.Text(letters, 10, float32(20+line*14), float32(10+line), draw2d.Regular, draw2d.MustHex("#ffffff"))
	}
	return &scene.Overlay{Drawing: drawing}
}

// alternatingUploads paints frames at two scales in turn, after a few to settle, and gives how
// many of the next frames changed the atlas (a new upload of it) and how long they took.
func alternatingUploads(test *testing.T, overlay *scene.Overlay, scales [2]float32, frames int) (int, time.Duration) {
	test.Helper()
	painter := newTestPainter(test)
	frame := testFrame()
	for step := range 8 {
		frame.Scale = scales[step%2]
		painter.Paint(overlay, nil, frame)
	}
	uploads, started := 0, time.Now()
	for step := range frames {
		frame.Scale = scales[step%2]
		before := painter.atlas.Version
		painter.Paint(overlay, nil, frame)
		if painter.atlas.Version != before {
			uploads++
		}
	}
	return uploads, time.Since(started)
}

// Two sizes taken in turn, frame after frame (a pinch that rocks between two zooms, two windows'
// worth of scales), settle in the atlas: once both have been drawn, it holds both, and frames stop
// changing it. When the two together do not fit at its side but each does alone, the atlas starts
// again at every frame instead of growing: every frame draws all its text again and the backend
// uploads the whole atlas again.
func TestTwoSizesInTurnSettleInTheAtlas(test *testing.T) {
	examples := []struct {
		lines  int
		scales [2]float32
	}{{4, [2]float32{1, 1.5}}, {1, [2]float32{3, 4}}, {6, [2]float32{2, 3}}}
	for _, example := range examples {
		uploads, took := alternatingUploads(test, wordyOverlay(example.lines), example.scales, 20)
		if uploads > 0 {
			test.Errorf("%d lines at scales %v in turn: %d of 20 settled frames changed the atlas (%v for the 20)",
				example.lines, example.scales, uploads, took)
		}
	}
}

// as the painter's first pass over a frame lets it.
func storeInAFrame(atlas *Atlas, key entryKey, mask *image.Alpha) {
	atlas.beginFrame()
	atlas.store(key, mask, atlasEntry{})
	atlas.restartable, atlas.restarted = false, false
}

// Two pictures that do not fit together, shown in turn: the first time one comes back, the atlas
// starts again, as a zoom passing through sizes would; the second time running, the atlas grows
// so both settle in it, rather than emptying it at every frame.
func TestTheAtlasGrowsOnlyWhenAPictureComesBackTwiceRunning(test *testing.T) {
	atlas := newAtlas()
	const side = initialAtlasSize * 3 / 5 // two cannot share the atlas, across or down
	mask := image.NewAlpha(image.Rect(0, 0, side, side))
	first, second := entryKey{kind: 1, size: side}, entryKey{kind: 2, size: side}
	storeInAFrame(atlas, first, mask)
	storeInAFrame(atlas, second, mask) // starts again: the first is dropped
	storeInAFrame(atlas, first, mask)  // came back once: starts again
	if atlas.Size() != initialAtlasSize {
		test.Fatalf("a picture coming back once grew the atlas to %d", atlas.Size())
	}
	storeInAFrame(atlas, second, mask) // came back twice running: grows
	if atlas.Size() <= initialAtlasSize {
		test.Errorf("a picture coming back twice running left the atlas at %d", atlas.Size())
	}
}
