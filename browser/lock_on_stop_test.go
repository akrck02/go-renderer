//go:build js && wasm

package browser

import (
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// Hunter q, round 65: the pointer lock (55d6cc2) when the program stops.

// A program that stops while the browser has not yet answered its request for the lock leaves the
// page free: the browser grants a lock some moments after the press asked, and once Detach took
// the listeners off nothing hears it, so the page would keep the pointer for a program that has
// gone, until the person presses Escape. Detach leaves the lock only when the canvas already held
// it, not when it was asked; it now leaves an asked one too.
func TestAProgramStoppedWhileItsLockIsAskedLeavesThePageFree(test *testing.T) {
	element := fakePage(test)
	canvas, state := &Canvas{element: element, changed: func() {}}, input.NewState()
	canvas.Attach(state)
	state.LockCursor(true)
	canvas.pointerPressed(mouseEvent(0, 1)) // the request: the browser answers later
	canvas.Detach()                         // the program stops first
	document := js.Global().Get("document")
	document.Set("pointerLockElement", element) // the browser's answer arrives, and nothing hears it
	if exits := document.Get("lockExits").Int(); exits == 0 {
		test.Error("the program stopped with its lock asked for and never let it go")
	}
}

// Leaving a lock that was only asked may not cancel the request: the browser can still grant it
// after the program stopped. The page hears that one answer, lets the lock go, and then takes its
// listener off, so it is left as the program found it.
func TestALockGrantedAfterTheProgramStoppedIsLetGo(test *testing.T) {
	element := fakePage(test)
	canvas, state := &Canvas{element: element, changed: func() {}}, input.NewState()
	canvas.Attach(state)
	state.LockCursor(true)
	canvas.pointerPressed(mouseEvent(0, 1))
	canvas.Detach()
	document := js.Global().Get("document")
	before := document.Get("lockExits").Int()
	document.Set("pointerLockElement", element) // the browser grants the lock late
	for _, listener := range listenersOf("document", "pointerlockchange") {
		listener.Invoke(js.ValueOf(map[string]any{}))
	}
	if document.Get("lockExits").Int() == before {
		test.Error("a lock granted after the program stopped was kept")
	}
	if left := js.Global().Get("pageListeners").Length(); left != 0 {
		test.Errorf("%d listeners left on the page after the late answer", left)
	}
}
