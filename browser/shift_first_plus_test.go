//go:build js && wasm

package browser

import (
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// Hunter q, round 135: the Spanish + key pressed with Shift before it was ever pressed without.

// The page reads a shifted key by its place, unless it saw that place write + or - without Shift
// before. A person who holds Shift to zoom faster from the start presses the Spanish + key (where
// the US layout has ]) only with Shift: it writes "*", the page has never seen it write "+", and
// reads ]. The desktop reads the key by its unshifted character and zooms; the page must agree
// where the browser tells the layout. Elsewhere it cannot: the Belgian $ key, at the same place,
// writes "*" with Shift too (TestAShiftedKeyIsReadByWhatItWritesWithoutShift).
func TestTheSpanishPlusKeyFirstPressedWithShiftIsPlus(test *testing.T) {
	saved := js.Global().Call("eval", `Object.getOwnPropertyDescriptor(globalThis, "navigator")`)
	test.Cleanup(func() {
		js.Global().Get("Object").Call("defineProperty", js.Global(), "navigator", saved)
	})
	canvas, state := keyboardCanvas(test)
	useLayout(test, canvas, `[["BracketRight", "+"], ["Slash", "-"]]`) // Spanish
	canvas.keyPressed(keyEvent("ShiftLeft", "Shift", false, false, false))
	canvas.keyPressed(keyEvent("BracketRight", "*", false, false, false))
	if !state.Down(input.KeyPlus) || state.Down(input.KeyRightBracket) {
		test.Errorf("Shift and + hold KeyPlus %v and KeyRightBracket %v, want KeyPlus alone",
			state.Down(input.KeyPlus), state.Down(input.KeyRightBracket))
	}
}
