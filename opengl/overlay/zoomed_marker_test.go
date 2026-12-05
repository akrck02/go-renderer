package overlay

import (
	"runtime"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 57: the overlay under stress.

// largestAllocationForAShape is what painting one shape on an 800 × 600 frame may allocate, in
// bytes: a few frames' worth of the frame's own pixels.
const largestAllocationForAShape = 32 << 20

// A round marker zoomed far past the frame (a map's pin, its radius half its side) costs what the
// frame shows of it: each radius is drawn whole as a disc mask of its own (Atlas.disc, 2r × 2r
// pixels) before the atlas finds no room for it, so a 12,000-pixel circle allocates over 200 MB and
// takes over 3 s in one frame, and a zoom through such sizes draws a new one every frame.
func TestARoundMarkerZoomedFarPastTheFrameCostsWhatTheFrameShows(test *testing.T) {
	test.Skip("hunter: a rounded rectangle of a 6,000-pixel radius draws a 12,000² disc mask: over 200 MB and 3 s in one frame (severity 2, pre-existing)")
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	const side = 12000
	marker := &draw2d.List{}
	marker.Rectangle(draw2d.Rectangle{X: 400 - side/2, Y: 300 - side/2, Width: side, Height: side}, side/2, draw2d.Color{1, 0, 0, 1}, draw2d.Color{}, 0)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	painter.Paint(&scene.Overlay{Drawing: marker}, nil, Frame{Width: 800, Height: 600, Scale: 1})
	runtime.ReadMemStats(&after)
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > largestAllocationForAShape {
		test.Errorf("painting one marker allocated %d MB", allocated>>20)
	}
}
