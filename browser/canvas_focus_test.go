//go:build js && wasm

package browser

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// A finger on the canvas when the page loses the focus never sends its lift: the next touch after
// the focus comes back must still be the first finger, the pointer, not a second one.
func TestATouchAfterTheFocusCameBackIsThePointer(test *testing.T) {
	state := input.NewState()
	canvas := &Canvas{state: state}
	canvas.fingers.Begin(state, 1, 10, 10, 1)
	canvas.lostFocus()
	state.Feed().EndFrame()
	canvas.fingers.Begin(state, 2, 50, 50, 1)
	if !state.ButtonPressed(input.MouseLeft) {
		test.Fatal("the first touch after the focus came back did not press the pointer")
	}
	if state.CursorX != 50 || state.CursorY != 50 {
		test.Errorf("the pointer is at %v, %v; want the new touch's 50, 50", state.CursorX, state.CursorY)
	}
}
