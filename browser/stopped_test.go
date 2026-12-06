//go:build js && wasm

package browser

import (
	"errors"
	"syscall/js"
	"testing"
)

// The visitor reads whether the program never started or stopped after drawing, and why: only an
// error Run returned after drawing reads "Stopped".
func TestThePageSaysWhetherTheProgramCouldNotStartOrStopped(test *testing.T) {
	fakePage(test)
	body := js.Global().Get("Object").New()
	js.Global().Get("document").Set("body", body)
	lost := errors.New("the context is gone")
	for _, each := range []struct {
		reason any
		want   string
	}{
		{errors.New("no WebGL2"), "Could not start: no WebGL2"},
		{"index out of range", "Could not start: index out of range"},
		{stoppedAfterDrawing{lost}, "Stopped: the context is gone"},
	} {
		ShowWhyItStopped(each.reason)
		if shown := body.Get("textContent").String(); shown != each.want {
			test.Errorf("the page shows %q, want %q", shown, each.want)
		}
	}
}

// An error Run returned after drawing still is, and reads as, the error that ended it.
func TestAnErrorAfterDrawingIsTheErrorThatEndedRun(test *testing.T) {
	stopped := error(stoppedAfterDrawing{WebGL2Missing})
	if !errors.Is(stopped, WebGL2Missing) || stopped.Error() != WebGL2Missing.Error() {
		test.Errorf("%v does not match or read as %v", stopped, WebGL2Missing)
	}
}
