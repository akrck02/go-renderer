package windowloop

import (
	"math"
	"testing"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/input"
)

// The window's size and the cursor reach the input state in layout pixels, divided by the zoom.
// After SetZoom the next frame gets the window's size divided by the new zoom, but the cursor
// keeps the position the old zoom gave it until the pointer moves: a click right after zooming
// with the keyboard (control and plus) lands where the pointer was in the old layout.
func TestTheCursorFollowsTheZoomWithoutMoving(test *testing.T) {
	window := openScreenTestWindow(test, 800, 500)
	state := input.NewState()
	test.Cleanup(func() { SetZoom(1) })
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
	window := openScreenTestWindow(test, 800, 500)
	state := input.NewState()
	test.Cleanup(func() { SetZoom(1) })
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
	test.Cleanup(func() { SetZoom(1) })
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

// Each window keeps the zoom its sizes were given with: after SetZoom, a window whose sizes were
// given again does not make another's look up to date, so each loop gives its own window the new
// size.
func TestEachWindowFollowsTheZoomOnItsOwn(test *testing.T) {
	first, second := openScreenTestWindow(test, 800, 500), openScreenTestWindow(test, 600, 400)
	firstState, secondState := input.NewState(), input.NewState()
	test.Cleanup(func() { SetZoom(1) })
	UpdateSizes(first, firstState)
	UpdateSizes(second, secondState)
	SetZoom(2)
	UpdateSizes(first, firstState)
	if !zoomChanged(second) {
		test.Fatal("the second window's sizes were taken for up to date once the first had the new zoom")
	}
	UpdateSizes(second, secondState)
	if secondState.WindowWidth != 300 || zoomChanged(second) {
		test.Errorf("the second window is %d layout pixels wide at zoom 2, want 300", secondState.WindowWidth)
	}
}

// The pointer is captured while the application asks for it, and released when it asks no more.
func TestTheCursorLockFollowsTheApplicationsRequest(test *testing.T) {
	window := openScreenTestWindow(test, 400, 300)
	state, lock := input.NewState(), CursorLock{}
	for _, wanted := range []bool{true, false} {
		state.LockCursor(wanted)
		lock.Apply(window, state)
		if captured := window.GetInputMode(glfw.CursorMode) == glfw.CursorDisabled; captured != wanted {
			test.Errorf("asked for a lock %v, the pointer is captured: %v", wanted, captured)
		}
	}
}
