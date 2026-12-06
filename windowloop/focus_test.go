package windowloop

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// A window opened under a still pointer knows where it is at once, so a click that gives it the
// focus is measured from there; GLFW itself tells a position only once the pointer moves.
func TestAWindowKnowsWhereAStillPointerIsWhenItOpens(test *testing.T) {
	window := openScreenTestWindow(test, 400, 300)
	window.SetCursorPos(120, 80)
	showFor(window, settleWait/4)
	if x, y := window.GetCursorPos(); x != 120 || y != 80 {
		test.Skipf("the window system did not move the pointer (it is at %v, %v)", x, y)
	}
	state := input.NewState()
	ForwardInput(window, state)
	shrink := missingScaleOf(window)
	if state.CursorX != 120/shrink || state.CursorY != 80/shrink {
		test.Errorf("the state's cursor is at %v, %v, want %v, %v", state.CursorX, state.CursorY, 120/shrink, 80/shrink)
	}
	state.Feed().SetButton(input.MouseLeft, true)
	state.Feed().SetButton(input.MouseLeft, false)
	if !state.Clicked(input.MouseLeft) {
		test.Error("a still click right after the window opened is no click")
	}
}

// Losing the focus lets go of what is held, whose releases would reach another window; gaining it
// reads the pointer again, wherever it went meanwhile.
func TestTheFocusLetsGoWhenLostAndReadsThePointerWhenGained(test *testing.T) {
	window := openScreenTestWindow(test, 400, 300)
	state := input.NewState()
	ForwardInput(window, state)
	state.Feed().SetKey(input.KeyW, true)
	focusChanged(window, state, false)
	if state.Down(input.KeyW) {
		test.Error("W is still held after the window lost the focus")
	}
	window.SetCursorPos(200, 150)
	showFor(window, settleWait/4)
	if x, y := window.GetCursorPos(); x != 200 || y != 150 {
		test.Skipf("the window system did not move the pointer (it is at %v, %v)", x, y)
	}
	state.Feed().MoveCursor(-1, -1) // what the state last heard, before the pointer moved away
	focusChanged(window, state, true)
	if shrink := missingScaleOf(window); state.CursorX != 200/shrink || state.CursorY != 150/shrink {
		test.Errorf("after the focus came back the cursor is at %v, %v, want %v, %v", state.CursorX, state.CursorY, 200/shrink, 150/shrink)
	}
}
