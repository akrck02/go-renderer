package windowloop

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// The window's size and the cursor reach the input state in layout pixels, divided by the zoom.
// After SetZoom the next frame gets the window's size divided by the new zoom, but the cursor
// keeps the position the old zoom gave it until the pointer moves: a click right after zooming
// with the keyboard (control and plus) lands where the pointer was in the old layout.
func TestTheCursorFollowsTheZoomWithoutMoving(test *testing.T) {
	test.Skip("hunter: after SetZoom the cursor stays in the old zoom's layout pixels until it moves (severity 2)")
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
