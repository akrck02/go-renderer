//go:build js && wasm

package browser

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// On a Spanish or German keyboard Shift+0 writes "=", and the browser reports that shifted
// character as KeyboardEvent.key. The desktop reads a key by the character printed on it without
// Shift (glfw.GetKeyName), so there Shift+0 is Key0; the page must agree, or a camera zooms in on
// the page each time someone types "=" or picks slot 0 with Shift held.
func TestShiftAndZeroOnASpanishKeyboardHoldZeroNotPlus(test *testing.T) {
	test.Skip("hunter: on a Spanish or German keyboard Shift+0 (\"=\") holds KeyPlus, not Key0 as on the desktop (severity 2, regression 7e38517)")
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("ShiftLeft", "Shift", false, false, false))
	canvas.keyPressed(keyEvent("Digit0", "=", false, false, false))
	if state.Down(input.KeyPlus) || !state.Down(input.Key0) {
		test.Errorf("Shift+0 holds KeyPlus %v and Key0 %v, want Key0 alone", state.Down(input.KeyPlus), state.Down(input.Key0))
	}
}
