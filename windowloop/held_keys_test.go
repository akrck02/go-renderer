package windowloop

import (
	"testing"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/input"
)

// keyEvent drives a window's key callback with a key's press or release, as GLFW would; the
// modifiers GLFW passes along are not read (input keeps its own).
func keyEvent(window *glfw.Window, key glfw.Key, action glfw.Action) {
	callback := window.SetKeyCallback(nil)
	window.SetKeyCallback(callback)
	callback(window, key, glfw.GetKeyScancode(key), action, 0)
}

// Once both Shifts are let go, KeyShift is up: counting the keys held never keeps a key down.
func TestLettingGoOfBothShiftsLetsGoOfShift(test *testing.T) {
	window := openScreenTestWindow(test, 400, 300)
	state := input.NewState()
	ForwardInput(window, state)
	keyEvent(window, glfw.KeyLeftShift, glfw.Press)
	keyEvent(window, glfw.KeyRightShift, glfw.Press)
	keyEvent(window, glfw.KeyRightShift, glfw.Release)
	keyEvent(window, glfw.KeyLeftShift, glfw.Release)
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
	keyEvent(window, glfw.KeyLeftShift, glfw.Press)
	focus := window.SetFocusCallback(nil)
	window.SetFocusCallback(focus)
	focus(window, false)
	focus(window, true)
	keyEvent(window, glfw.KeyRightShift, glfw.Press)
	keyEvent(window, glfw.KeyRightShift, glfw.Release)
	state.Feed().EndFrame()
	if state.Down(input.KeyShift) {
		test.Error("KeyShift stays down for a Shift held when the window lost the focus")
	}
}

// Control+C sent all at once between two frames reads as Control+C at the step's end (input
// keeps a shortcut's modifier held until then), also when the hand moves from one Control to the
// other in between: the window lets go of KeyControl only with the last Control, and input still
// holds it to the step's end.
func TestAShortcutSentAtOnceAcrossBothControlsIsStillAShortcut(test *testing.T) {
	window := openScreenTestWindow(test, 400, 300)
	state := input.NewState()
	ForwardInput(window, state)
	keyEvent(window, glfw.KeyLeftControl, glfw.Press)
	keyEvent(window, glfw.KeyC, glfw.Press)
	keyEvent(window, glfw.KeyRightControl, glfw.Press)
	keyEvent(window, glfw.KeyLeftControl, glfw.Release)
	keyEvent(window, glfw.KeyC, glfw.Release)
	keyEvent(window, glfw.KeyRightControl, glfw.Release)
	if !state.Down(input.KeyControl) || !state.Pressed(input.KeyC) {
		test.Fatalf("Control held %v and C pressed %v at the step's end, want Control+C",
			state.Down(input.KeyControl), state.Pressed(input.KeyC))
	}
	state.Feed().EndFrame()
	if state.Down(input.KeyControl) {
		test.Error("KeyControl is still down a step after both Controls were let go")
	}
}
