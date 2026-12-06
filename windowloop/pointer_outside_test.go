package windowloop

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// Hunter q, round 87: the pointer leaving a desktop window.

// A pointer that leaves the window is off it once the frame ends, as on Android and in the
// browser (PointerLeaves): what was under it is no longer hovered. GLFW sends positions only while
// the pointer is over the window, and windowloop listens for no leaving, so the state keeps the
// last place inside and a control there stays hovered while the pointer is over another window.
func TestAPointerThatLeavesTheWindowIsOffIt(test *testing.T) {
	test.Skip("hunter: windowloop sets no cursor-enter callback, so a pointer moved off a desktop window leaves the state's cursor at its last place inside: hover stays on what was there (severity 2, pre-existing)")
	window := openScreenTestWindow(test, 400, 300)
	state := input.NewState()
	ForwardInput(window, state)
	window.SetCursorPos(200, 150)
	showFor(window, settleWait/4)
	if x, y := window.GetCursorPos(); x != 200 || y != 150 {
		test.Skipf("the window system did not move the pointer (it is at %v, %v)", x, y)
	}
	state.Feed().EndFrame()
	window.SetCursorPos(600, 500) // past the window's right and bottom edges
	showFor(window, settleWait/4)
	if x, y := window.GetCursorPos(); x != 600 || y != 500 {
		test.Skipf("the window system did not move the pointer off the window (it is at %v, %v)", x, y)
	}
	state.Feed().EndFrame()
	if width, height := window.GetSize(); state.CursorX >= 0 && state.CursorY >= 0 && state.CursorX < float64(width) && state.CursorY < float64(height) {
		test.Errorf("the pointer is off the window, but the state's cursor is at %v, %v, inside it", state.CursorX, state.CursorY)
	}
}
