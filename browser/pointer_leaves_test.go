//go:build js && wasm

package browser

import (
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// The mouse leaving the canvas takes the pointer off it, so nothing stays hovered; a drag, whose
// pointer the canvas captured, goes on; a finger is the TouchPointer's to lift.
func TestTheMouseLeavingTheCanvasIsOffItUnlessItDrags(test *testing.T) {
	for _, example := range []struct {
		name    string
		kind    string
		buttons int
		off     bool
	}{{"the mouse", "mouse", 0, true}, {"a drag", "mouse", 1, false}, {"a finger", "touch", 0, false}} {
		state := input.NewState()
		canvas := &Canvas{element: fakePage(test), state: state, buttons: example.buttons}
		state.Feed().MoveCursor(20, 20)
		canvas.pointerLeft(js.ValueOf(map[string]any{"pointerType": example.kind, "pointerId": 1}))
		state.Feed().EndFrame()
		if off := state.CursorX < 0; off != example.off {
			test.Errorf("%s leaving the canvas: off it %v, want %v (cursor at %v)", example.name, off, example.off, state.CursorX)
		}
	}
}
