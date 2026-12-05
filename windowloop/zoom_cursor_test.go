package windowloop

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// The window's size and the cursor reach the input state in layout pixels, divided by the zoom.
// After SetZoom the next frame gets the window's size divided by the new zoom, but the cursor
// keeps the position the old zoom gave it until the pointer moves: a click right after zooming
// with the keyboard (control and plus) lands where the pointer was in the old layout.
func TestTheCursorFollowsTheZoomWithoutMoving(test *testing.T) {
	window := openScreenTestWindow(test, 800, 500)
	state := input.NewState()
	test.Cleanup(func() { SetZoom(1); appliedZoom = 1 })
	UpdateSizes(window, state)
	state.Feed().MoveCursor(400, 200) // the pointer in the middle, as the callback gives it at zoom 1
	SetZoom(2)
	UpdateSizes(window, state) // what the loop does when the zoom changed
	if state.WindowWidth != 400 {
		test.Fatalf("at zoom 2 the window is %d layout pixels wide, want 400", state.WindowWidth)
	}
	if state.CursorX != 200 || state.CursorY != 100 {
		test.Errorf("at zoom 2 the unmoved pointer is at %v, %v; want 200, 100", state.CursorX, state.CursorY)
	}
}

// The loop reads the window's events before it sees that the zoom changed. A pointer that moves
// in between reaches the cursor callback, which already divides by the new zoom; UpdateSizes then
// scales that position again, as if it were still in the old zoom's pixels: zooming with control
// and the wheel while the hand moves leaves the cursor at half its place until the next move.
func TestACursorMovedAfterTheZoomChangedIsNotScaledTwice(test *testing.T) {
	test.Skip("hunter: a pointer moved between SetZoom and the loop's next UpdateSizes is scaled twice (severity 2)")
	window := openScreenTestWindow(test, 800, 500)
	state := input.NewState()
	test.Cleanup(func() { SetZoom(1); appliedZoom = 1 })
	ForwardInput(window, state)
	SetZoom(2)
	window.SetCursorPos(400, 200) // the pointer moves before the loop's next look at the zoom
	showFor(window, settleWait)
	if state.CursorX != 200 {
		test.Skipf("the window system gave no motion for the moved pointer (cursor at %v)", state.CursorX)
	}
	UpdateSizes(window, state) // what the loop does next, as the zoom changed
	if state.CursorX != 200 || state.CursorY != 100 {
		test.Errorf("at zoom 2 the pointer at 400, 200 window pixels is at %v, %v; want 200, 100", state.CursorX, state.CursorY)
	}
}

// Zooming in and back out with the pointer still brings the cursor back to where it was.
func TestZoomingInAndOutBringsTheCursorBack(test *testing.T) {
	window := openScreenTestWindow(test, 800, 500)
	state := input.NewState()
	test.Cleanup(func() { SetZoom(1); appliedZoom = 1 })
	UpdateSizes(window, state)
	state.Feed().MoveCursor(333, 111)
	for _, factor := range []float64{1.25, 3, 1} {
		SetZoom(factor)
		UpdateSizes(window, state)
		UpdateSizes(window, state) // a second look with nothing changed moves nothing
	}
	const rounding = 1e-9 // the scaling multiplies by ratios, which floating point rounds
	if math.Abs(state.CursorX-333) > rounding || math.Abs(state.CursorY-111) > rounding {
		test.Errorf("after zooming in and out the pointer is at %v, %v; want 333, 111", state.CursorX, state.CursorY)
	}
}
