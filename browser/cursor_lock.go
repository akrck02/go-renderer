//go:build js && wasm

package browser

import (
	"log/slog"
	"syscall/js"
)

// applyCursorLock locks the pointer to the canvas while the program asks (input.State's
// LockCursor), for a camera turned by the mouse, and lets it go when it asks no more, as the
// desktop's windowloop.CursorLock does. A browser locks the pointer only while the page answers a
// press or a key, so a request waits for the next one (answering is true then); letting go needs
// no such moment. The lock is the page's once the browser says so (pointerlockchange).
func (canvas *Canvas) applyCursorLock(answering bool) {
	wanted := canvas.state.CursorLocked()
	if wanted == canvas.cursorLocked {
		return
	}
	if !wanted {
		js.Global().Get("document").Call("exitPointerLock")
		return
	}
	if !answering {
		return
	}
	if !canvas.element.Get("requestPointerLock").Truthy() {
		canvas.cursorLockRefused() // a browser without the Pointer Lock API
		return
	}
	canvas.lockAsked = true
	settle(canvas.element.Call("requestPointerLock"))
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
func (canvas *Canvas) cursorLockChanged(js.Value) {
	locked := js.Global().Get("document").Get("pointerLockElement").Equal(canvas.element)
	canvas.lockAsked = false
	if canvas.cursorLocked && !locked && canvas.state.CursorLocked() {
		canvas.state.LockCursor(false)
	}
	canvas.cursorLocked = locked
}

// cursorLockRefused tells, once, that the browser would not lock the pointer: the program goes on
// with a free pointer. Each press would ask again, so later refusals say nothing.
func (canvas *Canvas) cursorLockRefused() {
	if canvas.lockRefusalTold {
		return
	}
	canvas.lockRefusalTold = true
	slog.Warn(CursorLockRefused.Error())
}

// lockedPointerMoved moves the cursor by the pointer's movement: a locked pointer stays where it
// was on the page, and the browser tells only how far it moved. The cursor goes on past the
// canvas's edges, as GLFW's does with the cursor disabled, so a camera reads the same deltas.
func (canvas *Canvas) lockedPointerMoved(event js.Value) {
	state := canvas.state
	state.Feed().MoveCursor(state.CursorX+event.Get("movementX").Float(), state.CursorY+event.Get("movementY").Float())
}
