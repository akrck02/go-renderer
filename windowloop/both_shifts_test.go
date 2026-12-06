package windowloop

import (
	"testing"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/input"
)

// Hunter q, round 135: the desktop's side of the page's two Shift keys (636abe0).

// Both Shift keys stand for KeyShift. Typing fast, a hand often presses the right Shift while the
// left is still down; letting go of one leaves the other held, so KeyShift must stay down, as the
// page now keeps it, or a game that runs with Shift stops running while its player still holds it.
func TestOnTheDesktopLettingGoOfOneShiftKeepsTheOtherHeld(test *testing.T) {
	test.Skip("hunter: on the desktop letting go of one Shift (or Control, Alt, Super, or one of the two + keys) lets go of the key while the other is still held, as the page did before 636abe0 (severity 2, pre-existing)")
	window := openScreenTestWindow(test, 400, 300)
	state := input.NewState()
	ForwardInput(window, state)
	pressKey := window.SetKeyCallback(nil) // the callback ForwardInput set, driven here as GLFW would
	window.SetKeyCallback(pressKey)
	pressKey(window, glfw.KeyLeftShift, glfw.GetKeyScancode(glfw.KeyLeftShift), glfw.Press, glfw.ModShift)
	pressKey(window, glfw.KeyRightShift, glfw.GetKeyScancode(glfw.KeyRightShift), glfw.Press, glfw.ModShift)
	pressKey(window, glfw.KeyRightShift, glfw.GetKeyScancode(glfw.KeyRightShift), glfw.Release, glfw.ModShift)
	state.Feed().EndFrame()
	if !state.Down(input.KeyShift) {
		test.Error("KeyShift is up while the left Shift is still held")
	}
}
