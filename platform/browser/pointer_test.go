//go:build js && wasm

package browser

import (
	"math"
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// A wheel scrolls in the input's lines, its notches, up positive as in GLFW, whatever unit the
// browser counts in: pixels, lines of text (three a notch) or pages (a window's height).
func TestTheWheelScrollsInLinesUpPositive(test *testing.T) {
	const pageHeight = 300
	if lines := wheelLines(100, 0, pageHeight); lines != -1 {
		test.Errorf("a notch down in pixels = %v lines, want -1", lines)
	}
	if lines := wheelLines(-3, 1, pageHeight); lines != 1 {
		test.Errorf("a notch up in three lines of text = %v, want 1", lines)
	}
	if lines := wheelLines(-1, 2, pageHeight); lines != 3 {
		test.Errorf("a page up of 300 pixels = %v, want 3", lines)
	}
}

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

// wheelEvent is a WheelEvent turned down by delta in a unit of deltaMode (0 pixels, 1 lines,
// 2 pages), with the preventDefault that wheelTurned calls.
func wheelEvent(delta float64, deltaMode int) js.Value {
	event := js.Global().Get("Object").New()
	event.Set("deltaY", delta)
	event.Set("deltaX", 0)
	event.Set("deltaMode", deltaMode)
	event.Set("preventDefault", js.FuncOf(func(js.Value, []js.Value) any { return nil }))
	return event
}

// scrolledBy is how many of the input's lines one wheel event scrolls a canvas 300 layout pixels
// high.
func scrolledBy(test *testing.T, event js.Value) float64 {
	state := input.NewState()
	state.WindowWidth, state.WindowHeight = 400, 300
	canvas := &Canvas{element: fakePage(test), state: state}
	canvas.wheelTurned(event)
	return state.ScrollDelta
}

// sameScrollTolerance is how far apart, as a ratio, two browsers may count the same turn of the
// wheel: their notches differ a little (100 or 120 pixels), not threefold.
const sameScrollTolerance = 1.5

// The input's line of scroll is a mouse wheel's notch (input.PixelsPerScrollLine, 100 layout
// pixels), and a program reads ScrollDelta in it whatever the browser. Browsers report the same
// notch in different units: Chrome in pixels (deltaY 100), Firefox in lines of text (deltaY 3,
// the system's three lines a notch). A page, with the system set to scroll a screen at a time, is
// the same: Chrome reports the screen's height in pixels (here 3 lines), Firefox one page. Each
// unit must come out as the same notches, a page by the window's height (here none is set, so
// the canvas's).
func TestTheSameTurnOfTheWheelScrollsTheSameInEveryBrowsersUnit(test *testing.T) {
	for _, example := range []struct {
		name            string
		inPixels, other js.Value
	}{
		{"a notch, in lines", wheelEvent(input.PixelsPerScrollLine, 0), wheelEvent(3, wheelInLines)},
		{"a screen, in pages", wheelEvent(300, 0), wheelEvent(1, wheelInPages)},
	} {
		pixels, other := scrolledBy(test, example.inPixels), scrolledBy(test, example.other)
		if ratio := math.Abs(other / pixels); ratio > sameScrollTolerance || ratio < 1/sameScrollTolerance {
			test.Errorf("%s scrolled %v lines, in pixels %v", example.name, other, pixels)
		}
	}
}

// windowHeight is the browser window's height in layout pixels in pageOfAWindowScrolls: three
// times the fake page's canvas, as a canvas set into a page with more around it is.
const windowHeight = 900

// UI Events defines DOM_DELTA_PAGE as "a single screen or a demarcated page": a page of scroll is
// the screen's, the window's viewport, whatever element the pointer is over; a browser counting
// in pixels reports it as about the viewport's height too. So a page is counted by the window's
// height, not the canvas's: a canvas 300 high in a window 900 high scrolls 9 notches a page, not 3.
func TestAPageOfScrollIsTheWindowsNotTheCanvass(test *testing.T) {
	element := fakePage(test)
	saved := js.Global().Get("innerHeight")
	js.Global().Set("innerHeight", windowHeight)
	test.Cleanup(func() { js.Global().Set("innerHeight", saved) })
	state := input.NewState()
	state.WindowWidth, state.WindowHeight = 400, 300
	canvas := &Canvas{element: element, state: state}
	canvas.wheelTurned(wheelEvent(1, wheelInPages))
	want := -float64(windowHeight) / input.PixelsPerScrollLine
	if ratio := state.ScrollDelta / want; math.Abs(ratio-1) > 0.5 {
		test.Errorf("a page down in a window %d high scrolled %v notches; a page of it is %v", windowHeight, state.ScrollDelta, want)
	}
}

// A page turned before the window or the canvas has a height still scrolls: it is counted as
// fallbackPageHeight, not as nothing.
func TestAPageOfScrollBeforeAnySizeIsNotLost(test *testing.T) {
	element := fakePage(test)
	saved := js.Global().Get("innerHeight")
	js.Global().Set("innerHeight", js.Undefined())
	test.Cleanup(func() { js.Global().Set("innerHeight", saved) })
	state := input.NewState()
	canvas := &Canvas{element: element, state: state}
	canvas.wheelTurned(wheelEvent(1, wheelInPages))
	if state.ScrollDelta >= 0 {
		test.Errorf("a page down with no size yet scrolled %v notches, want some down", state.ScrollDelta)
	}
}

// The page loses the focus in the middle of a drag (a system dialog opens). The drag ends with no
// click, and the release that arrives later, through the canvas's capture, presses nothing again.
func TestLosingTheFocusInADragEndsItWithoutAClick(test *testing.T) {
	element := fakePage(test)
	state := input.NewState()
	canvas := &Canvas{element: element, state: state}
	canvas.pointerPressed(mouseEvent(0, 1))
	state.Feed().EndFrame()
	canvas.lostFocus()
	if state.Button(input.MouseLeft) || state.Clicked(input.MouseLeft) {
		test.Fatalf("after the focus went: held %v, clicked %v; want neither", state.Button(input.MouseLeft), state.Clicked(input.MouseLeft))
	}
	state.Feed().EndFrame()
	canvas.pointerMoved(mouseEvent(-1, 1))
	canvas.pointerReleased(mouseEvent(0, 0))
	if state.Button(input.MouseLeft) || state.Clicked(input.MouseLeft) || state.ButtonPressed(input.MouseLeft) {
		test.Error("the drag's late moves and release pressed or clicked the button again")
	}
}
