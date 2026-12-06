//go:build js && wasm

package browser

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// On a Spanish keyboard + has a key of its own, which writes "*" with Shift. Once read as + without
// Shift, it stays KeyPlus with Shift held, as on the desktop, which reads a key by its unshifted
// character: zooming in with Shift held to go faster still zooms.
func TestTheSpanishPlusKeyStaysPlusWithShift(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("BracketRight", "+", false, false, false))
	canvas.keyReleased(keyEvent("BracketRight", "+", false, false, false))
	state.Feed().EndFrame()
	canvas.keyPressed(keyEvent("ShiftLeft", "Shift", false, false, false))
	canvas.keyPressed(keyEvent("BracketRight", "*", false, false, false))
	if !state.Down(input.KeyPlus) || state.Down(input.KeyRightBracket) {
		test.Errorf("Shift and + hold KeyPlus %v and KeyRightBracket %v, want KeyPlus alone",
			state.Down(input.KeyPlus), state.Down(input.KeyRightBracket))
	}
}

// Each of a modifier's keys holds it: letting go of one Control or Alt while the other is down
// leaves it held, as with Shift, and letting go of both lets go of it.
func TestAModifierIsLetGoWhenBothItsKeysAre(test *testing.T) {
	for name, places := range map[string][2]string{"Control": {"ControlLeft", "ControlRight"}, "Alt": {"AltLeft", "AltRight"}} {
		canvas, state := keyboardCanvas(test)
		key := keysFromCodes[places[0]]
		canvas.keyPressed(keyEvent(places[0], name, false, false, false))
		canvas.keyPressed(keyEvent(places[1], name, false, false, false))
		canvas.keyReleased(keyEvent(places[0], name, false, false, false))
		state.Feed().EndFrame()
		if !state.Down(key) {
			test.Errorf("%s is up while one of its keys is still held", name)
		}
		canvas.keyReleased(keyEvent(places[1], name, false, false, false))
		state.Feed().EndFrame()
		if state.Down(key) {
			test.Errorf("%s is still down after both its keys were let go", name)
		}
	}
}
