package overlay

import (
	"testing"
	"time"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 89: an atlas that starts again, at two sizes taken in turn.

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
	test.Skip("hunter: restartIfFull empties the atlas whenever a frame's text finds no room, and grows it only when one frame alone does not fit: four lines of text at scales 1 and 1.5 in turn (or one line at 3 and 4) restart it at every frame, each frame drawing all its glyphs twice and uploading the atlas again (severity 2, regression 84e5b4d)")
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
