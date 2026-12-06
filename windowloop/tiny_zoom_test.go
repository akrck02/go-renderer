package windowloop

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// Hunter q, round 60: SetZoom with numbers at the edge.

// A zoom SetZoom takes gives a window a size that is a number of layout pixels, however small the
// zoom asked for: one so small that the window's width divided by it no longer fits an int would
// lay the interface out in a window of negative width.
func TestAZoomSetZoomTakesGivesTheWindowAPositiveSize(test *testing.T) {
	window := openScreenTestWindow(test, 800, 500)
	state := input.NewState()
	test.Cleanup(func() { SetZoom(1) })
	UpdateSizes(window, state)
	SetZoom(1e-20)
	UpdateSizes(window, state)
	if state.WindowWidth <= 0 || state.WindowHeight <= 0 {
		test.Errorf("at zoom %v the window is %d × %d layout pixels", Zoom(), state.WindowWidth, state.WindowHeight)
	}
}

// A zoom below smallestZoom is taken as smallestZoom, so a pinch that keeps zooming out stops
// there rather than being refused where it was.
func TestAZoomBelowTheSmallestIsTheSmallest(test *testing.T) {
	test.Cleanup(func() { SetZoom(1) })
	for _, factor := range []float64{1e-20, smallestZoom / 2} {
		SetZoom(1)
		SetZoom(factor)
		if Zoom() != smallestZoom {
			test.Errorf("SetZoom(%v) gave %v; want %v", factor, Zoom(), smallestZoom)
		}
	}
}

// Hunter q, round 62: the zoom's floor (c332f62).

// A pinch that zoomed out to the floor zooms back in from it: Zoom reports the zoom taken, not the
// one asked for, so a pinch that multiplies the zoom it reads moves at once when it turns.
func TestAPinchZoomsBackInFromTheFloorAtOnce(test *testing.T) {
	test.Cleanup(func() { SetZoom(1) })
	SetZoom(1)
	for range 20 {
		SetZoom(Zoom() / 2) // pinching out, well past the floor
	}
	SetZoom(Zoom() * 2) // the fingers turn
	if Zoom() != 2*smallestZoom {
		test.Errorf("one step in from the floor the zoom is %v; want %v", Zoom(), 2*smallestZoom)
	}
}
