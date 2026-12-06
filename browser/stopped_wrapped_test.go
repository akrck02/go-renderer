//go:build js && wasm

package browser

import (
	"fmt"
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/failure"
)

// Hunter q, round 114: Run marks an error it ends with after drawing (stoppedAfterDrawing). A
// program wraps Run's error with its own words before it gives it to the page, and asks its code.

// Wrapped by the program, an error Run ended with after drawing still reads "Stopped", and its
// code is still the one that ended Run.
func TestAWrappedErrorAfterDrawingStillSaysStoppedWithItsCode(test *testing.T) {
	fakePage(test)
	body := js.Global().Get("Object").New()
	js.Global().Get("document").Set("body", body)
	wrapped := fmt.Errorf("the island: %w", error(stoppedAfterDrawing{failure.Wrap(FramePanicked, "index out of range", nil)}))
	ShowWhyItStopped(wrapped)
	if shown, want := body.Get("textContent").String(), "Stopped: the island: browser.frame-panicked: index out of range"; shown != want {
		test.Errorf("the page shows %q, want %q", shown, want)
	}
	if code := failure.CodeOf(wrapped); code != FramePanicked {
		test.Errorf("the wrapped error's code is %v, want %v", code, FramePanicked)
	}
}
