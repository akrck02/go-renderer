//go:build js && wasm

package browser

import (
	"syscall/js"

	"github.com/akrck02/go-renderer/input"
)

// isFinger tells a touch from a mouse or a pen: fingers can be several, and make gestures.
func isFinger(event js.Value) bool { return event.Get("pointerType").String() == "touch" }

// fingerOf is a pointer event's finger, with where it is in layout pixels.
func fingerOf(event js.Value) (int64, float32, float32) {
	return int64(event.Get("pointerId").Int()), float32(event.Get("offsetX").Float()), float32(event.Get("offsetY").Float())
}

func (canvas *Canvas) pointerMoved(event js.Value) {
	if isFinger(event) {
		finger, x, y := fingerOf(event)
		canvas.fingers.Move(canvas.state, finger, x, y, 1)
		return
	}
	if canvas.window.cursorLocked {
		canvas.lockedPointerMoved(event)
	} else {
		canvas.state.Feed().MoveCursor(event.Get("offsetX").Float(), event.Get("offsetY").Float())
	}
	if canvas.buttons != 0 { // only a press on the canvas starts a drag: not one from elsewhere
		canvas.followButtons(event.Get("buttons").Int())
	}
}

// followButtons presses and releases the mouse buttons whose bits (PointerEvent.buttons) changed. Pointer Events send
// pointerdown only for the first button down and pointerup only for the last one up: a button
// pressed or let go while another is held arrives as a pointermove, seen only in event.buttons.
func (canvas *Canvas) followButtons(held int) {
	for _, each := range mouseButtonBits {
		if held&each.bit != canvas.buttons&each.bit {
			canvas.state.Feed().SetButton(each.button, held&each.bit != 0)
		}
	}
	canvas.buttons = held
}

func (canvas *Canvas) pointerPressed(event js.Value) {
	canvas.element.Call("focus")
	canvas.answerRequests(true) // a press lets a page take the whole screen, and lock the pointer
	// keep receiving the pointer's events while it is held, even outside the canvas (a drag)
	canvas.element.Call("setPointerCapture", event.Get("pointerId"))
	event.Call("preventDefault")
	if isFinger(event) {
		finger, x, y := fingerOf(event)
		canvas.fingers.Begin(canvas.state, finger, x, y, 1)
		return
	}
	canvas.pointerMoved(event)
	canvas.followButtons(event.Get("buttons").Int())
}

func (canvas *Canvas) pointerReleased(event js.Value) {
	if isFinger(event) {
		finger, x, y := fingerOf(event)
		canvas.fingers.End(canvas.state, finger, x, y, 1)
		return
	}
	canvas.pointerMoved(event)
	canvas.followButtons(event.Get("buttons").Int())
}

// pointerLeft takes the mouse off the canvas when it leaves it, so what was under it is no longer
// hovered. A drag captures the pointer, and the browser sends this only once it ends; a finger's
// lifting is the TouchPointer's.
func (canvas *Canvas) pointerLeft(event js.Value) {
	if isFinger(event) || canvas.buttons != 0 {
		return
	}
	canvas.state.Feed().PointerLeaves()
}

// pointerCancelled lets everything go when the browser takes a gesture over (a pen's palm
// rejection, a pan the page scrolls): the person did not let go, so a held button ends without
// a click.
func (canvas *Canvas) pointerCancelled(event js.Value) {
	if isFinger(event) {
		canvas.fingers.Cancel(canvas.state)
		return
	}
	for _, each := range mouseButtonBits {
		if canvas.buttons&each.bit != 0 {
			canvas.state.Feed().CancelButton(each.button)
		}
	}
	canvas.buttons = 0
}

func (canvas *Canvas) wheelTurned(event js.Value) {
	mode := event.Get("deltaMode").Int()
	pageHeight := canvas.pageHeight()
	canvas.state.Feed().AddScroll(wheelLines(event.Get("deltaY").Float(), mode, pageHeight))
	canvas.state.Feed().AddHorizontalScroll(wheelLines(event.Get("deltaX").Float(), mode, pageHeight))
	event.Call("preventDefault")
}

// lockedPointerMoved moves the cursor by the pointer's movement: a locked pointer stays where it
// was on the page, and the browser tells only how far it moved. The cursor goes on past the
// canvas's edges, as GLFW's does with the cursor disabled, so a camera reads the same deltas.
func (canvas *Canvas) lockedPointerMoved(event js.Value) {
	state := canvas.state
	state.Feed().MoveCursor(state.CursorX+event.Get("movementX").Float(), state.CursorY+event.Get("movementY").Float())
}

// mouseButtonBits are the bits of PointerEvent.buttons (1 main, 2 secondary, 4 middle) for the
// input's buttons.
var mouseButtonBits = [...]struct {
	bit    int
	button input.MouseButton
}{{1, input.MouseLeft}, {2, input.MouseRight}, {4, input.MouseMiddle}}

// The units of WheelEvent.deltaMode besides pixels, its 0.
const (
	wheelInLines = 1
	wheelInPages = 2
)

// fallbackPageHeight is a page of scroll, in layout pixels, when neither the window nor the
// canvas has a height yet: a small laptop's viewport, so a page turned then is not lost.
const fallbackPageHeight = 600

// pageHeight is what a wheel's page scrolls, in layout pixels: one screen, the window's viewport
// (innerHeight) as UI Events defines DOM_DELTA_PAGE, whatever element the pointer is over; the
// canvas's height when the window does not tell.
func (canvas *Canvas) pageHeight() float64 {
	if inner := js.Global().Get("innerHeight"); inner.Type() == js.TypeNumber && inner.Float() > 0 {
		return inner.Float()
	}
	if canvas.state.WindowHeight > 0 {
		return float64(canvas.state.WindowHeight)
	}
	return fallbackPageHeight
}

// domLinesPerNotch is how many lines of text a browser that counts in lines (Firefox) reports for
// one notch of the wheel: the systems' usual three.
const domLinesPerNotch = 3

// wheelLines turns a WheelEvent's delta into the input's lines, a wheel's notches, with up positive
// as GLFW reports them; every unit of the event comes out the same for the same turn. Pixels are
// counted input.PixelsPerScrollLine to a notch, lines of text domLinesPerNotch to one, and a page
// is pageHeight layout pixels, the window's height, as a browser counting in pixels reports it.
func wheelLines(delta float64, deltaMode int, pageHeight float64) float64 {
	switch deltaMode {
	case wheelInLines:
		return -delta / domLinesPerNotch
	case wheelInPages:
		return -delta * pageHeight / input.PixelsPerScrollLine
	}
	return -delta / input.PixelsPerScrollLine
}
