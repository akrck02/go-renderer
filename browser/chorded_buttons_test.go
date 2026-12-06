//go:build js && wasm

package browser

import (
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// Hunter q, round 53: input under stress.

// mouseEvent is a pointer event of the mouse, as a browser sends it: the button that changed
// (-1 for none) and the buttons held after it, one bit each (1 left, 2 right).
func mouseEvent(button, buttons int) js.Value {
	event := js.ValueOf(map[string]any{"pointerType": "mouse", "pointerId": 1, "button": button,
		"buttons": buttons, "offsetX": 20, "offsetY": 20})
	event.Set("preventDefault", js.FuncOf(func(js.Value, []js.Value) any { return nil }))
	return event
}

// A second mouse button pressed while one is held, and the first let go before it, is followed:
// Pointer Events send pointerdown only for the first button down and pointerup only for the last
// up, and the presses and releases between as pointermove (the "chorded" buttons). Read only
// from pointerdown and pointerup, a left drag with a right click in it leaves the left button held
// for good, and the right never pressed.
func TestAButtonPressedWhileAnotherIsHeldIsFollowed(test *testing.T) {
	element := fakePage(test)
	element.Set("focus", js.FuncOf(func(js.Value, []js.Value) any { return nil }))
	state := input.NewState()
	canvas := &Canvas{element: element, state: state}
	canvas.pointerPressed(mouseEvent(0, 1)) // left down
	canvas.pointerMoved(mouseEvent(2, 3))   // right down while left is held
	rightPressed := state.ButtonPressed(input.MouseRight)
	canvas.pointerMoved(mouseEvent(0, 2))    // left up while right is held
	canvas.pointerReleased(mouseEvent(2, 0)) // right up, the last
	if !rightPressed {
		test.Error("the right button pressed during a left drag was never pressed")
	}
	if state.Button(input.MouseLeft) || state.Button(input.MouseRight) {
		test.Errorf("with every button let go, left held %v, right held %v", state.Button(input.MouseLeft), state.Button(input.MouseRight))
	}
}

// A drag that began outside the canvas and crosses it presses nothing: only a press on the canvas
// starts one, so the program sees no click it never got.
func TestADragFromOutsideTheCanvasPressesNothing(test *testing.T) {
	element := fakePage(test)
	state := input.NewState()
	canvas := &Canvas{element: element, state: state}
	canvas.pointerMoved(mouseEvent(-1, 1)) // the left button, held since before the canvas
	if state.Button(input.MouseLeft) {
		test.Error("a drag from outside the canvas pressed the left button")
	}
}
