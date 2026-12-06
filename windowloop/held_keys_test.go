package windowloop

import (
	"testing"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/input"
)

// shiftEvent drives a window's key callback with a Shift key's press or release, as GLFW would.
func shiftEvent(window *glfw.Window, key glfw.Key, action glfw.Action) {
	callback := window.SetKeyCallback(nil)
	window.SetKeyCallback(callback)
	callback(window, key, glfw.GetKeyScancode(key), action, glfw.ModShift)
}

// Once both Shifts are let go, KeyShift is up: counting the keys held never keeps a key down.
func TestLettingGoOfBothShiftsLetsGoOfShift(test *testing.T) {
	window := openScreenTestWindow(test, 400, 300)
	state := input.NewState()
	ForwardInput(window, state)
	shiftEvent(window, glfw.KeyLeftShift, glfw.Press)
	shiftEvent(window, glfw.KeyRightShift, glfw.Press)
	shiftEvent(window, glfw.KeyRightShift, glfw.Release)
	shiftEvent(window, glfw.KeyLeftShift, glfw.Release)
	state.Feed().EndFrame()
	if state.Down(input.KeyShift) {
		test.Error("KeyShift is down with both Shift keys let go")
	}
}

// Losing the focus lets go of every key, and of what the window knew was held: a Shift held then
// (its release goes to another window) does not keep KeyShift down after the other is let go.
func TestAShiftHeldWhenTheFocusWasLostIsForgotten(test *testing.T) {
	window := openScreenTestWindow(test, 400, 300)
	state := input.NewState()
	ForwardInput(window, state)
	shiftEvent(window, glfw.KeyLeftShift, glfw.Press)
	focus := window.SetFocusCallback(nil)
	window.SetFocusCallback(focus)
	focus(window, false)
	focus(window, true)
	shiftEvent(window, glfw.KeyRightShift, glfw.Press)
	shiftEvent(window, glfw.KeyRightShift, glfw.Release)
	state.Feed().EndFrame()
	if state.Down(input.KeyShift) {
		test.Error("KeyShift stays down for a Shift held when the window lost the focus")
	}
}
