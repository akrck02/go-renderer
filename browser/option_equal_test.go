//go:build js && wasm

package browser

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// On a Mac, Option changes what a key writes: Option with the US = key writes "≠", without Shift.
// The page takes that press as the = place writing something else, and from then on reads Shift
// with = ("+", the US way to zoom in) as no key, until = is pressed alone. The desktop names the
// key by what it writes with no modifier (glfw.GetKeyName), so there both presses are KeyPlus.
func TestOptionWithTheUSEqualKeyDoesNotStopShiftWithItFromZooming(test *testing.T) {
	test.Skip("hunter: a press of Option with the US = key (\"≠\") marks the = place as writing something else, so Shift with = (\"+\") holds no key until = is pressed alone (severity 2, regression 0e57118)")
	canvas, state := keyboardCanvas(test)
	const control, option, command = false, true, false
	canvas.keyPressed(keyEvent("Equal", "≠", control, option, command))
	canvas.keyReleased(keyEvent("Equal", "≠", control, option, command))
	state.Feed().EndFrame()
	canvas.keyPressed(keyEvent("ShiftLeft", "Shift", false, false, false))
	canvas.keyPressed(keyEvent("Equal", "+", false, false, false))
	if !state.Down(input.KeyPlus) {
		test.Error("Shift with the US = key, after Option with it, does not hold KeyPlus")
	}
}
