//go:build js && wasm

package browser

import (
	"bytes"
	"log/slog"
	"strings"
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// lockedCanvas is a canvas on the fake page, attached to a new input state.
func lockedCanvas(test *testing.T) (*Canvas, *input.State, js.Value) {
	test.Helper()
	element := fakePage(test)
	canvas, state := &Canvas{element: element, changed: func() {}}, input.NewState()
	canvas.Attach(state)
	test.Cleanup(canvas.Detach)
	return canvas, state, element
}

// browserLocks says, as the browser does with pointerlockchange, that the canvas holds the
// pointer now (or not, given null).
func browserLocks(canvas *Canvas, element js.Value) {
	js.Global().Get("document").Set("pointerLockElement", element)
	canvas.window.cursorLockChanged(canvas.element, canvas.asked())
}

// A browser locks the pointer only while the page answers a press or a key: a program that asks
// for the lock in its update waits for the next press, which asks the browser once.
func TestALockAskedBetweenPressesIsAskedOfTheBrowserAtTheNextPress(test *testing.T) {
	canvas, state, element := lockedCanvas(test)
	state.LockCursor(true)
	canvas.window.applyCursorLock(canvas.element, canvas.asked(), false) // the end of a frame: no press to answer
	if requests := element.Get("lockRequests").Int(); requests != 0 {
		test.Fatalf("the lock was asked %d times outside a press", requests)
	}
	canvas.pointerPressed(mouseEvent(0, 1))
	if requests := element.Get("lockRequests").Int(); requests != 1 {
		test.Errorf("the press asked for the lock %d times, want 1", requests)
	}
}

// While the pointer is locked it stays put on the page and the browser tells only its movement:
// the cursor moves by it, so a camera turned by the mouse reads the same deltas as on the desktop.
func TestALockedPointersMovementMovesTheCursor(test *testing.T) {
	canvas, state, element := lockedCanvas(test)
	state.Feed().MoveCursor(100, 100)
	state.LockCursor(true)
	browserLocks(canvas, element)
	event := mouseEvent(-1, 0)
	event.Set("movementX", 5)
	event.Set("movementY", -3)
	state.CursorDeltaX, state.CursorDeltaY = 0, 0
	canvas.pointerMoved(event)
	if state.CursorDeltaX != 5 || state.CursorDeltaY != -3 {
		test.Errorf("the cursor moved by %v, %v; want 5, -3", state.CursorDeltaX, state.CursorDeltaY)
	}
}

// Escape ends the lock in every browser, whatever the page wants: the program then no longer asks
// for it, as when the person leaves the whole screen, instead of locking again at the next press.
func TestALockThePersonEndedIsNoLongerAsked(test *testing.T) {
	canvas, state, element := lockedCanvas(test)
	state.LockCursor(true)
	browserLocks(canvas, element)
	browserLocks(canvas, js.Null())
	if state.CursorLocked() {
		test.Error("the program still asks for a lock the person ended")
	}
}

// A program that no longer asks for the lock has the browser let go of the pointer, at once.
func TestALockTheProgramLetsGoIsLeft(test *testing.T) {
	canvas, state, element := lockedCanvas(test)
	state.LockCursor(true)
	browserLocks(canvas, element)
	state.LockCursor(false)
	canvas.window.applyCursorLock(canvas.element, canvas.asked(), false)
	if exits := js.Global().Get("document").Get("lockExits").Int(); exits != 1 {
		test.Errorf("the page asked to leave the lock %d times, want 1", exits)
	}
}

// A browser that refuses the lock (a sandboxed frame, a request too soon after Escape) is told of
// once, with the code, on log/slog's default logger; nothing panics, and later refusals say
// nothing.
func TestARefusedLockIsReportedOnceWithItsCode(test *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	test.Cleanup(func() { slog.SetDefault(previous) })
	_, state, _ := lockedCanvas(test)
	state.LockCursor(true)
	for range 2 {
		for _, listener := range listenersOf("document", "pointerlockerror") {
			listener.Invoke(js.ValueOf(map[string]any{}))
		}
	}
	if count := strings.Count(logged.String(), CursorLockRefused.Name()); count != 1 {
		test.Errorf("the refusal was told %d times, want 1:\n%s", count, logged.String())
	}
}

// listenersOf is the handlers the fake page keeps for one event of one target.
func listenersOf(target, event string) []js.Value {
	var found []js.Value
	listeners := js.Global().Get("pageListeners")
	for index := range listeners.Length() {
		listener := listeners.Index(index)
		if listener.Get("name").String() == target && listener.Get("type").String() == event {
			found = append(found, listener.Get("handle"))
		}
	}
	return found
}
