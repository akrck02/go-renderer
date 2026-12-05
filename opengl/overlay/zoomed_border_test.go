package overlay

import (
	"runtime"
	"testing"
	"time"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// paintedCost paints one list on an 800 × 600 frame with a new painter and gives what it
// allocated, in bytes, and how long it took.
func paintedCost(test *testing.T, list *draw2d.List) (uint64, time.Duration) {
	test.Helper()
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	started := time.Now()
	painter.Paint(&scene.Overlay{Drawing: list}, nil, Frame{Width: 800, Height: 600, Scale: 1})
	took := time.Since(started)
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc, took
}

// zoomedSide is the side of a round marker zoomed far past the frame, in pixels.
const zoomedSide = 12000

// A round marker's border zoomed far past the frame costs what the frame shows, as its fill does:
// the ring is drawn no larger than the largest disc and stretched.
func TestARoundBorderZoomedFarPastTheFrameCostsWhatTheFrameShows(test *testing.T) {
	marker := &draw2d.List{}
	marker.Rectangle(draw2d.Rectangle{X: 400 - zoomedSide/2, Y: 300 - zoomedSide/2, Width: zoomedSide, Height: zoomedSide},
		zoomedSide/2, draw2d.Color{}, draw2d.Color{0, 0, 0, 1}, 40)
	if allocated, took := paintedCost(test, marker); allocated > largestAllocationForAShape {
		test.Errorf("painting one border allocated %d MB in %v", allocated>>20, took)
	}
}

// A round shadow zoomed far past the frame costs what the frame shows: the soft disc is drawn no
// larger than the largest disc and stretched.
func TestARoundShadowZoomedFarPastTheFrameCostsWhatTheFrameShows(test *testing.T) {
	marker := &draw2d.List{}
	marker.Shadow(draw2d.Rectangle{X: 400 - zoomedSide/2, Y: 300 - zoomedSide/2, Width: zoomedSide, Height: zoomedSide},
		zoomedSide/2, 200, 0, draw2d.Color{0, 0, 0, 0.5})
	if allocated, took := paintedCost(test, marker); allocated > largestAllocationForAShape {
		test.Errorf("painting one shadow allocated %d MB in %v", allocated>>20, took)
	}
}
