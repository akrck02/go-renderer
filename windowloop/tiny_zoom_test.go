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
	test.Skip("hunter: SetZoom takes 1e-20, and UpdateSizes then gives the window -9223372036854775808 layout pixels a side (severity 1, pre-existing)")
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
