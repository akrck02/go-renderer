//go:build js && wasm

package browser

import (
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// The desktop knows the keys where the US layout writes = and - only by the character they write
// (windowloop, b069bdc): on a Spanish keyboard they write ¡ and ', which must not zoom a camera.
// Where the browser tells the layout, the page reads them so from the first press, with Shift or
// not, and a key there that writes + still zooms.
func TestTheUSEqualAndMinusPlacesFollowTheLayout(test *testing.T) {
	saved := js.Global().Call("eval", `Object.getOwnPropertyDescriptor(globalThis, "navigator")`)
	test.Cleanup(func() {
		js.Global().Get("Object").Call("defineProperty", js.Global(), "navigator", saved)
	})
	canvas, state := keyboardCanvas(test)
	useLayout(test, canvas, `[["Equal", "¡"], ["Minus", "'"], ["BracketRight", "+"], ["Slash", "-"]]`) // Spanish
	canvas.keyPressed(keyEvent("ShiftLeft", "Shift", false, false, false))
	canvas.keyPressed(keyEvent("Equal", "¿", false, false, false))
	canvas.keyPressed(keyEvent("Minus", "?", false, false, false))
	if state.Down(input.KeyPlus) || state.Down(input.KeyMinus) {
		test.Errorf("Shift with the Spanish ¡ and ' keys holds KeyPlus %v and KeyMinus %v, want neither",
			state.Down(input.KeyPlus), state.Down(input.KeyMinus))
	}
	useLayout(test, canvas, `[["Equal", "="], ["Minus", "-"], ["BracketRight", "]"], ["Slash", "/"]]`) // US
	canvas.keyPressed(keyEvent("Minus", "_", false, false, false))
	if !state.Down(input.KeyMinus) {
		test.Error("Shift with the US - key, after a switch from Spanish, does not hold KeyMinus")
	}
}

// Without the layout, a key at the US = or - place that writes something else without Shift is
// known from that press on: the Spanish ' key holds no key, then or later with Shift.
func TestAKeyAtTheUSMinusPlaceWritingSomethingElseIsNoKey(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("Minus", "'", false, false, false))
	pressedAlone := state.Down(input.KeyMinus)
	canvas.keyReleased(keyEvent("Minus", "'", false, false, false))
	state.Feed().EndFrame()
	canvas.keyPressed(keyEvent("ShiftLeft", "Shift", false, false, false))
	canvas.keyPressed(keyEvent("Minus", "?", false, false, false))
	if pressedAlone || state.Down(input.KeyMinus) {
		test.Error("the Spanish ' key holds KeyMinus")
	}
}

// A press with a modifier is read as the desktop reads it, by what its place writes alone, but
// teaches nothing: Option with the US = key (≠ on a Mac) still zooms in, and Control with the
// Spanish - key still zooms out, as it wrote "-" there.
func TestAPressWithAModifierIsReadByItsPlaceAndTeachesNothing(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("Equal", "≠", false, true, false))
	canvas.keyPressed(keyEvent("Slash", "-", true, false, false))
	if !state.Down(input.KeyPlus) || !state.Down(input.KeyMinus) {
		test.Errorf("Option with = holds KeyPlus %v, Control with the Spanish - holds KeyMinus %v, want both",
			state.Down(input.KeyPlus), state.Down(input.KeyMinus))
	}
}
