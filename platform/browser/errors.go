//go:build js && wasm

package browser

import "github.com/akrck02/go-renderer/failure"

// Codes of the errors OpenCanvas and the renderers return.
var (
	// CanvasNotFound is a page with no canvas of the id asked for (or no canvas at all).
	CanvasNotFound = failure.Define("browser.canvas-not-found", "the page has no canvas with that id")
	// WebGL2Missing is a browser that cannot give the canvas a WebGL2 context.
	WebGL2Missing = failure.Define("browser.webgl2-missing", "this browser has no WebGL2")
	// CursorLockRefused is a browser that would not lock the pointer to the canvas (no Pointer
	// Lock API, a sandboxed frame, or asked again too soon after Escape). It is not returned but
	// reported once on log/slog's default logger: the program goes on with a free pointer.
	CursorLockRefused = failure.Define("browser.cursor-lock-refused", "the browser would not lock the pointer to the canvas")
	// FramePanicked is a frame (an update step or drawing) that panicked. Run ends with it rather
	// than let the program die inside the browser's callback, so the program can tell the page;
	// the panic's stack goes to the console.
	FramePanicked = failure.Define("browser.frame-panicked", "a frame panicked")
	// RemakePanicked is the function given to WebGL.OnRestored panicking as it made the renderers
	// again. Run ends with it, as with FramePanicked.
	RemakePanicked = failure.Define("browser.remake-panicked", "making the renderers again panicked")
)
