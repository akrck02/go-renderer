//go:build js && wasm

package browser

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// Hunter q, round 135: the Spanish + key pressed with Shift before it was ever pressed without.

// The page reads a shifted key by its place, unless it saw that place write + or - without Shift
// before. A person who holds Shift to zoom faster from the start presses the Spanish + key (where
// the US layout has ]) only with Shift: it writes "*", the page has never seen it write "+", and
// reads ]. The desktop reads the key by its unshifted character and zooms; the page must agree.
func TestTheSpanishPlusKeyFirstPressedWithShiftIsPlus(test *testing.T) {
	test.Skip("hunter: the Spanish + key pressed with Shift before it was ever pressed without is read as ], not KeyPlus as on the desktop (severity 2, pre-existing)")
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("ShiftLeft", "Shift", false, false, false))
	canvas.keyPressed(keyEvent("BracketRight", "*", false, false, false))
	if !state.Down(input.KeyPlus) || state.Down(input.KeyRightBracket) {
		test.Errorf("Shift and + hold KeyPlus %v and KeyRightBracket %v, want KeyPlus alone",
			state.Down(input.KeyPlus), state.Down(input.KeyRightBracket))
	}
}
