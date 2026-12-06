//go:build js && wasm

// Package browser runs go-renderer programs in a web browser, built with GOOS=js GOARCH=wasm: a
// canvas stands in for the window, its DOM events become an input.State, WebGL2 draws through the
// gles renderers, and requestAnimationFrame drives the same fixed-step loop as the desktop, drawing
// only when something happens.
package browser

import (
	"syscall/js"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/input"
)

// Canvas is the page's drawing surface and the source of its input. It fills its place in the
// page (its CSS size) and draws at the screen's density, so text stays sharp on high-density
// screens.
type Canvas struct {
	element  js.Value
	state    *input.State
	detaches []func() // each listener and observer the canvas added, taken off again
	buttons  int      // the mouse buttons held, as PointerEvent.buttons' bits
	// window carries out what the program asks of its window: the pointer's shape and lock, the
	// whole screen (window_requests.go)
	window  windowRequests
	fingers input.TouchPointer // a phone's or a tablet's fingers, as the pointer and as touches
	keys    keyboard           // the keys held, and what each place writes (keyboard.go)
	// changed is called after every event, so the loop can schedule a frame.
	changed func()
}

// OpenCanvas takes the page's canvas whose id attribute is identifier (the first canvas when it
// is empty).
func OpenCanvas(identifier string) (*Canvas, error) {
	document := js.Global().Get("document")
	var element js.Value
	if identifier == "" {
		element = document.Call("querySelector", "canvas")
	} else {
		element = document.Call("getElementById", identifier)
	}
	if element.IsNull() || element.IsUndefined() {
		return nil, failure.Wrap(CanvasNotFound, identifier, nil)
	}
	// the canvas takes keyboard focus, and touches on it are the program's, not the page's scroll
	element.Set("tabIndex", 0)
	element.Get("style").Set("touchAction", "none")
	element.Get("style").Set("outline", "none")
	return &Canvas{element: element, changed: func() {}}, nil
}

// attach makes the canvas fill an input.State from now on: pointer, wheel, keyboard, size and the
// layout of a pad that connects.
func (canvas *Canvas) attach(state *input.State) {
	canvas.state = state
	state.Clipboard = &pageClipboard{}
	canvas.updateSize()
	canvas.listen(canvas.element, "pointermove", canvas.pointerMoved)
	canvas.listen(canvas.element, "pointerdown", canvas.pointerPressed)
	canvas.listen(canvas.element, "pointerup", canvas.pointerReleased)
	canvas.listen(canvas.element, "pointercancel", canvas.pointerCancelled)
	canvas.listen(canvas.element, "pointerleave", canvas.pointerLeft)
	canvas.listen(canvas.element, "wheel", canvas.wheelTurned)
	canvas.listen(canvas.element, "contextmenu", func(event js.Value) { event.Call("preventDefault") })
	canvas.listen(canvas.element, "keydown", canvas.keyPressed)
	canvas.listen(canvas.element, "keyup", canvas.keyReleased)
	canvas.listen(canvas.element, "blur", func(js.Value) { canvas.lostFocus() })
	canvas.listen(canvas.element, "focus", func(js.Value) { canvas.readLayout(nil) }) // the layout may have changed meanwhile
	canvas.readLayout(nil)
	canvas.listen(js.Global().Get("document"), "paste", canvas.pasted)
	canvas.listen(js.Global().Get("document"), "fullscreenchange", func(js.Value) { canvas.window.fullscreenChanged(canvas.asked()) })
	canvas.listen(js.Global().Get("document"), "pointerlockchange", func(js.Value) {
		canvas.window.cursorLockChanged(canvas.element, canvas.asked())
	})
	canvas.listen(js.Global().Get("document"), "pointerlockerror", func(js.Value) { canvas.window.lockRefused() })
	canvas.listen(js.Global(), "gamepadconnected", canvas.padConnected)
	canvas.observeSize()
	canvas.watchDensity()
}

// listen adds an event listener that cannot be passive, so it may stop the page's own reaction
// (scrolling on a wheel turn, moving focus on Tab).
func (canvas *Canvas) listen(target js.Value, event string, handle func(event js.Value)) {
	function := js.FuncOf(func(_ js.Value, arguments []js.Value) any {
		handle(arguments[0])
		canvas.changed()
		return nil
	})
	options := map[string]any{"passive": false}
	target.Call("addEventListener", event, function, options)
	canvas.detaches = append(canvas.detaches, func() {
		target.Call("removeEventListener", event, function, options)
		function.Release()
	})
}

// Detach takes off what Run attached: a program that stops, while the page goes on, leaves no
// listener behind (the document's would call into a program that has exited).
func (canvas *Canvas) Detach() {
	canvas.window.leave(canvas.element)
	for _, detach := range canvas.detaches {
		detach()
	}
	canvas.detaches = nil
}

// padConnected sets the pad's layout from the vendor in the name the browser gives it.
func (canvas *Canvas) padConnected(event js.Value) {
	canvas.state.Feed().SetPadLayout(input.PadLayoutFromName(event.Get("gamepad").Get("id").String()))
}

// asked is what the program asks of its window, which the page carries out (windowRequests).
func (canvas *Canvas) asked() *input.Requests { return &canvas.state.Requests }

// answerRequests puts the canvas on the whole screen and locks the pointer as the program asks.
// answering is true while the page answers a press or a key, the only moments a browser grants
// either.
func (canvas *Canvas) answerRequests(answering bool) {
	canvas.window.applyFullscreen(canvas.element, canvas.asked(), answering)
	canvas.window.applyCursorLock(canvas.element, canvas.asked(), answering)
}
