//go:build js && wasm

package browser

import (
	"errors"
	"fmt"
	"runtime/debug"
	"syscall/js"

	"github.com/akrck02/go-renderer/failure"
)

// stoppedAfterDrawing is an error Run ended with after it had drawn a frame. It reads and matches
// as the error it holds; ShowWhyItStopped reads from it that the program had started. Carrying
// this in the error, not in a flag of the package, ties it to the run the error came from: a page
// that runs its program again and fails before Run gets an error without it.
type stoppedAfterDrawing struct{ err error }

func (stopped stoppedAfterDrawing) Error() string { return stopped.err.Error() }
func (stopped stoppedAfterDrawing) Unwrap() error { return stopped.err }

// ShowWhyItStopped replaces the page's content with why the program stopped: an error Run or the
// program's setup returned, or a value it panicked with. It reads "Stopped: …" for an error Run
// returned after drawing a frame, and "Could not start: …" for anything else. A program that ends
// on its own prints the reason only to the browser's console, and the visitor would see a blank
// canvas.
func ShowWhyItStopped(reason any) {
	prefix := "Could not start: "
	if err, isError := reason.(error); isError && errors.As(err, new(stoppedAfterDrawing)) {
		prefix = "Stopped: "
	}
	js.Global().Get("document").Get("body").Set("textContent", prefix+fmt.Sprint(reason))
}

// finishOnPanic ends Run with FramePanicked when the frame panicked. Left alone, the panic would
// end the program inside the browser's callback: Run would never return, and the program could
// not tell the page why it stopped.
func (loop *frameLoop) finishOnPanic() {
	if value := recover(); value != nil {
		loop.finishWithPanic(FramePanicked, value)
	}
}

// finishRunOnPanic is finishOnPanic for the program's code that the page's events run outside a
// frame (OnRestored's remake): the running Run ends with RemakePanicked. With no Run running, the
// panic goes on.
func finishRunOnPanic() {
	value := recover()
	if value == nil {
		return
	}
	loop := currentLoop()
	if loop == nil {
		panic(value)
	}
	loop.finishWithPanic(RemakePanicked, value)
}

// finishWithPanic writes a panic's stack to the console and ends Run with code and its value.
func (loop *frameLoop) finishWithPanic(code *failure.Code, value any) {
	// println writes at once; writing to os.Stderr here would wait on a JavaScript callback, which
	// cannot run while this one does.
	println("panic: " + fmt.Sprint(value) + "\n\n" + string(debug.Stack()))
	loop.finish(failure.Wrap(code, fmt.Sprint(value), nil))
}

// finish ends the loop, from inside its last frame (no other frame is asked for): it lets go of the
// page, a timer still pending and its own callbacks.
func (loop *frameLoop) finish(err error) {
	loop.mutex.Lock()
	loop.stopped = true
	if loop.scheduled { // finishing outside a frame (a remake that panicked): its next one is off
		js.Global().Call("cancelAnimationFrame", loop.frameRequest)
		loop.scheduled = false
	}
	loop.mutex.Unlock()
	if err != nil && loop.drew {
		err = stoppedAfterDrawing{err}
	}
	if loop.timerPending {
		js.Global().Call("clearTimeout", loop.timer)
		loop.timerPending = false
	}
	loop.canvas.Detach()
	loop.frameCallback.Release()
	loop.timerCallback.Release()
	running.Lock()
	if current == loop {
		current = nil
	}
	running.Unlock()
	loop.done <- err
}
