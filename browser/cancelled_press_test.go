//go:build js && wasm

package browser

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// A press the browser cancels (pointercancel: a pen's palm rejection, a gesture the page takes
// over) lets go of the button, but the person never let go, so it is no click: a button under
// the pen would otherwise act when nobody released it.
func TestAPressTheBrowserCancelsIsNotAClick(test *testing.T) {
	element := fakePage(test)
	state := input.NewState()
	canvas := &Canvas{element: element, state: state}
	canvas.pointerPressed(mouseEvent(0, 1))
	canvas.pointerCancelled(mouseEvent(-1, 0))
	if state.Button(input.MouseLeft) || state.Clicked(input.MouseLeft) {
		test.Errorf("a cancelled press: held %v, clicked %v; want neither", state.Button(input.MouseLeft), state.Clicked(input.MouseLeft))
	}
	canvas.pointerPressed(mouseEvent(0, 1))
	if !state.Button(input.MouseLeft) {
		test.Error("the next press after a cancelled one is not pressed")
	}
}
