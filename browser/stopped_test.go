//go:build js && wasm

package browser

import (
	"errors"
	"syscall/js"
	"testing"
)

// The visitor reads whether the program never started or stopped after drawing, and why.
func TestThePageSaysWhetherTheProgramCouldNotStartOrStopped(test *testing.T) {
	fakePage(test)
	body := js.Global().Get("Object").New()
	js.Global().Get("document").Set("body", body)
	drew := drewAFrame.Load()
	test.Cleanup(func() { drewAFrame.Store(drew) })
	for _, each := range []struct {
		drewAFrame bool
		reason     any
		want       string
	}{
		{false, errors.New("no WebGL2"), "Could not start: no WebGL2"},
		{true, "index out of range", "Stopped: index out of range"},
	} {
		drewAFrame.Store(each.drewAFrame)
		ShowWhyItStopped(each.reason)
		if shown := body.Get("textContent").String(); shown != each.want {
			test.Errorf("the page shows %q, want %q", shown, each.want)
		}
	}
}
