package windowloop

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// Hunter q, round 60: SetZoom with numbers at the edge.

// A zoom SetZoom takes gives a window a size that is a number of layout pixels: SetZoom refuses 0,
// negatives and NaN, but takes a positive zoom so small that the window's width divided by it no
// longer fits an int, and the interface is laid out in a window of negative width.
func TestAZoomSetZoomTakesGivesTheWindowAPositiveSize(test *testing.T) {
	window := openScreenTestWindow(test, 800, 500)
	state := input.NewState()
	test.Cleanup(func() { SetZoom(1) })
	UpdateSizes(window, state)
	SetZoom(1e-20)
	if Zoom() != 1e-20 {
		return // refused: nothing to lay out
	}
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
