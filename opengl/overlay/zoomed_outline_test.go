package overlay

import (
	"runtime"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 61: the 256-pixel disc cap (37af61a) reaches the fill, not the outline or the
// shadow.

// allocatedPainting is how many bytes painting a drawing into an 800 × 600 frame allocates.
func allocatedPainting(test *testing.T, drawing *draw2d.List) uint64 {
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	painter.Paint(&scene.Overlay{Drawing: drawing}, nil, Frame{Width: 800, Height: 600, Scale: 1})
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// zoomedMarker is a round marker 12,000 pixels across, centred on an 800 × 600 frame.
const zoomedMarkerSide = 12000

var zoomedMarker = draw2d.Rectangle{X: 400 - zoomedMarkerSide/2, Y: 300 - zoomedMarkerSide/2, Width: zoomedMarkerSide, Height: zoomedMarkerSide}

// A round marker with a border, zoomed far past the frame, costs what the frame shows: the border
// is a ring, and ring masks are drawn at the corner's own radius, with no cap.
func TestAnOutlinedMarkerZoomedFarPastTheFrameCostsWhatTheFrameShows(test *testing.T) {
	test.Skip("hunter: Atlas.ring has no largestDiscRadius cap: a bordered marker 12,000 px across allocates hundreds of MB (severity 2, pre-existing, missed by 37af61a)")
	marker := &draw2d.List{}
	marker.Rectangle(zoomedMarker, zoomedMarkerSide/2, draw2d.Color{1, 0, 0, 1}, draw2d.Color{0, 0, 0, 1}, 2)
	if allocated := allocatedPainting(test, marker); allocated > largestAllocationForAShape {
		test.Errorf("painting one outlined marker allocated %d MB", allocated>>20)
	}
}

// A round marker's shadow, zoomed far past the frame, costs what the frame shows.
func TestAShadowedMarkerZoomedFarPastTheFrameCostsWhatTheFrameShows(test *testing.T) {
	test.Skip("hunter: Atlas.shadow has no largestDiscRadius cap: a marker's shadow 12,000 px across allocates hundreds of MB (severity 2, pre-existing, missed by 37af61a)")
	marker := &draw2d.List{}
	marker.Shadow(zoomedMarker, zoomedMarkerSide/2, 12, 4, draw2d.Color{0, 0, 0, 0.3})
	if allocated := allocatedPainting(test, marker); allocated > largestAllocationForAShape {
		test.Errorf("painting one marker's shadow allocated %d MB", allocated>>20)
	}
}
