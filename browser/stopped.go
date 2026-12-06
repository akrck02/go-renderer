//go:build js && wasm

package browser

import (
	"errors"
	"fmt"
	"syscall/js"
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
