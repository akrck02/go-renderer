//go:build js && wasm

package browser

import (
	"fmt"
	"sync/atomic"
	"syscall/js"
)

// drewAFrame is whether the current run has drawn a frame, so ShowWhyItStopped can tell a program
// that could not start from one that stopped later. Each Run starts it false, and a Run that ends
// without an error sets it false again: a page that runs its program a second time and fails
// before Run has not started it.
var drewAFrame atomic.Bool

// ShowWhyItStopped replaces the page's content with why the program stopped: an error Run or the
// program's setup returned, or a value it panicked with. It reads "Could not start: …" until Run
// has drawn a frame, and "Stopped: …" after. A program that ends on its own prints the reason
// only to the browser's console, and the visitor would see a blank canvas.
func ShowWhyItStopped(reason any) {
	prefix := "Could not start: "
	if drewAFrame.Load() {
		prefix = "Stopped: "
	}
	js.Global().Get("document").Get("body").Set("textContent", prefix+fmt.Sprint(reason))
}
