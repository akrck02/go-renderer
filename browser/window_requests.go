//go:build js && wasm

package browser

import (
	"log/slog"
	"syscall/js"

	"github.com/akrck02/go-renderer/input"
)

// windowRequests carries out on the page what a program asks of its window (input.Requests): the
// pointer's shape, the whole screen and the pointer's lock, and follows the person changing them
// (Escape). It keeps what it last set and what the browser last said; the canvas hands it the
// element and the requests at each call.
type windowRequests struct {
	shape input.CursorShape // the pointer's shape set on the canvas
	// cursorLocked is the browser's pointer lock on the canvas, as its last pointerlockchange said
	cursorLocked    bool
	lockRefusalTold bool // a refused lock was reported (CursorLockRefused), once
	lockAsked       bool // a lock was asked of the browser, which has not answered yet
	// page is the page's document, read once: reading it again would allocate a new js.Value in
	// every frame (applyFullscreen runs in each one)
	page js.Value
}

// document is the page's document, read the first time it is needed.
func (window *windowRequests) document() js.Value {
	if window.page.IsUndefined() {
		window.page = js.Global().Get("document")
	}
	return window.page
}

// showCursor gives the canvas the pointer's shape the program asks for, when it changed.
func (window *windowRequests) showCursor(element js.Value, asked *input.Requests) {
	shape := asked.CursorShape()
	if shape == window.shape {
		return
	}
	window.shape = shape
	element.Get("style").Set("cursor", cursorStyles[shape])
}

// applyFullscreen puts the canvas on the whole screen when the program asks, or takes it off. A
// browser lets a page take the whole screen only while it answers a key or a click, so the
// program's request waits for the next one (answering is true then); leaving it needs no such
// moment.
func (window *windowRequests) applyFullscreen(element js.Value, asked *input.Requests, answering bool) {
	document := window.document()
	shown := document.Get("fullscreenElement")
	on := !shown.IsNull() && !shown.IsUndefined()
	wanted := asked.Fullscreen()
	if wanted == on || wanted && (!answering || !element.Get("requestFullscreen").Truthy()) {
		return
	}
	if wanted {
		element.Call("requestFullscreen")
		return
	}
	document.Call("exitFullscreen")
}

// fullscreenChanged follows the person leaving the whole screen themselves (Escape): the program
// no longer asks for it.
func (window *windowRequests) fullscreenChanged(asked *input.Requests) {
	shown := js.Global().Get("document").Get("fullscreenElement")
	if shown.IsNull() || shown.IsUndefined() {
		asked.SetFullscreen(false)
	}
}

// applyCursorLock locks the pointer to the canvas while the program asks (input.State's
// LockCursor), for a camera turned by the mouse, and lets it go when it asks no more, as the
// desktop's windowloop.CursorLock does. A browser locks the pointer only while the page answers a
// press or a key, so a request waits for the next one (answering is true then); letting go needs
// no such moment. The lock is the page's once the browser says so (pointerlockchange).
func (window *windowRequests) applyCursorLock(element js.Value, asked *input.Requests, answering bool) {
	wanted := asked.CursorLocked()
	if wanted == window.cursorLocked {
		return
	}
	if !wanted {
		js.Global().Get("document").Call("exitPointerLock")
		return
	}
	if !answering {
		return
	}
	if !element.Get("requestPointerLock").Truthy() {
		window.cursorLockRefused() // a browser without the Pointer Lock API
		return
	}
	window.lockAsked = true
	settle(element.Call("requestPointerLock"))
}

// leaveLateLock lets go of a lock the browser grants after the program stopped: the request was
// asked by a press, the answer comes some moments later, and with the canvas's listeners gone
// nothing else would hear it, so the page would keep the pointer until Escape. It listens for the
// one answer, granted or refused, and then takes itself off.
func leaveLateLock(element js.Value) {
	document := js.Global().Get("document")
	var answered js.Func
	answered = js.FuncOf(func(js.Value, []js.Value) any {
		if document.Get("pointerLockElement").Equal(element) {
			document.Call("exitPointerLock")
		}
		document.Call("removeEventListener", "pointerlockchange", answered)
		document.Call("removeEventListener", "pointerlockerror", answered)
		answered.Release()
		return nil
	})
	document.Call("addEventListener", "pointerlockchange", answered)
	document.Call("addEventListener", "pointerlockerror", answered)
}

// settle waits for what requestPointerLock answered, when it is a promise (newer browsers), so a
// refusal is not printed as an unhandled rejection: pointerlockerror reports it instead.
func settle(answer js.Value) {
	if answer.Type() != js.TypeObject || !answer.Get("then").Truthy() {
		return
	}
	var settled js.Func
	settled = js.FuncOf(func(js.Value, []js.Value) any {
		settled.Release()
		return nil
	})
	answer.Call("then", settled, settled)
}

// cursorLockChanged follows the browser's lock. A lock the browser ended while the program still
// asks for it was the person's doing (Escape): the program no longer asks, as when they leave the
// whole screen.
func (window *windowRequests) cursorLockChanged(element js.Value, asked *input.Requests) {
	locked := js.Global().Get("document").Get("pointerLockElement").Equal(element)
	window.lockAsked = false
	if window.cursorLocked && !locked && asked.CursorLocked() {
		asked.LockCursor(false)
	}
	window.cursorLocked = locked
}

// lockRefused follows the browser refusing a lock asked (pointerlockerror).
func (window *windowRequests) lockRefused() {
	window.lockAsked = false
	window.cursorLockRefused()
}

// leave lets go of the pointer's lock as the program stops, and of one the browser may still grant.
func (window *windowRequests) leave(element js.Value) {
	if window.cursorLocked || window.lockAsked {
		js.Global().Get("document").Call("exitPointerLock")
	}
	if window.lockAsked {
		leaveLateLock(element)
	}
}

// cursorLockRefused tells, once, that the browser would not lock the pointer: the program goes on
// with a free pointer. Each press would ask again, so later refusals say nothing.
func (window *windowRequests) cursorLockRefused() {
	if window.lockRefusalTold {
		return
	}
	window.lockRefusalTold = true
	slog.Warn(CursorLockRefused.Error())
}

// cursorStyles are the CSS cursors for the input's pointer shapes.
var cursorStyles = map[input.CursorShape]string{
	input.CursorArrow:            "default",
	input.CursorText:             "text",
	input.CursorHand:             "pointer",
	input.CursorResizeHorizontal: "ew-resize",
	input.CursorResizeVertical:   "ns-resize",
	input.CursorMove:             "move",
}
