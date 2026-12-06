//go:build js && wasm

package browser

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// Both Shift keys stand for KeyShift. Typing fast, a hand often presses the right Shift while the
// left is still down; letting go of one leaves the other held, so KeyShift must stay down, or a
// game that runs with Shift stops running while its player still holds it.
func TestLettingGoOfOneShiftKeepsTheOtherHeld(test *testing.T) {
	test.Skip("hunter: letting go of one Shift (or Control, or Alt) lets go of KeyShift while the other is still held (severity 2, pre-existing)")
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("ShiftLeft", "Shift", false, false, false))
	canvas.keyPressed(keyEvent("ShiftRight", "Shift", false, false, false))
	canvas.keyReleased(keyEvent("ShiftRight", "Shift", false, false, false))
	state.Feed().EndFrame()
	if !state.Down(input.KeyShift) {
		test.Error("KeyShift is up while the left Shift is still held")
	}
}
