//go:build js && wasm

package browser

import (
	"errors"
	"syscall/js"
	"testing"
	"time"

	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/window"
)

// Hunter q, round 107: the panics a program's code can make while Run runs it in a page, inside a
// frame and outside one, and what the page says about them.

// runWithWebGL starts Run on the fake page, over a WebGL context that draws nothing, with an
// application whose Update and Draw call the given functions, and waits until its loop runs.
func runWithWebGL(test *testing.T, update func(), draw func()) (*WebGL, chan error) {
	test.Helper()
	element := fakePage(test)
	element.Set("getContext", js.Global().Call("eval", "() => "+countingContext))
	canvas := &Canvas{element: element, changed: func() {}}
	webgl, err := canvas.WebGL(true)
	if err != nil {
		test.Fatal(err)
	}
	app := &window.Application{Input: input.NewState(), Options: window.Options{DrawOnDemand: true}}
	app.Update = func(*window.Application, float64) error { update(); return nil }
	returned := make(chan error, 1)
	go func() { returned <- Run(canvas, app, func() error { draw(); return nil }) }()
	waitForLoop(test)
	return webgl, returned
}

// runReturned is what Run returned within a second, and whether it did.
func runReturned(returned chan error) (error, bool) {
	select {
	case err := <-returned:
		return err, true
	case <-time.After(time.Second):
		return nil, false
	}
}

// An update step that panics is a frame that panics, as a drawing that does: Run ends with
// FramePanicked, and no other frame is asked of the browser.
func TestAnUpdateThatPanicsEndsRunWithFramePanicked(test *testing.T) {
	_, returned := runWithWebGL(test, func() { panic("the update fell over") }, func() {})
	js.Global().Call("deliverFrames")
	err, ended := runReturned(returned)
	if !ended || !errors.Is(err, FramePanicked) {
		test.Fatalf("after an update panicked Run returned %v (ended: %v), want browser.frame-panicked", err, ended)
	}
	if pending := js.Global().Get("pendingFrames").Length(); pending != 0 {
		test.Errorf("%d frames are still asked of the browser after Run ended", pending)
	}
	Stop() // the loop has ended: nothing is left to stop, and nothing waits
}

// The renderers a program makes again when its context comes back are its code too, run from the
// browser's webglcontextrestored event rather than from a frame. A panic there must end Run as a
// frame's does, so the page can say why; escaping, it ends the program inside the browser's
// callback, Run never returns and the page stays blank.
func TestARemakeThatPanicsEndsRunWithAnError(test *testing.T) {
	test.Skip("hunter: OnRestored's remake runs in the webglcontextrestored listener, outside the frame Run recovers, so its panic escapes: Run never returns and the page cannot say why (severity 2, pre-existing; c46 724eff7 covers frames only)")
	webgl, returned := runWithWebGL(test, func() {}, func() {})
	webgl.OnRestored(func() { panic("the new renderer fell over") })
	panicked := caught(func() { sendToPage("webglcontextrestored", js.Global().Get("Object").New()) })
	if panicked != nil {
		test.Errorf("the remake's panic escaped the page's event: %v", panicked)
	}
	js.Global().Call("deliverFrames")
	if err, ended := runReturned(returned); !ended || err == nil {
		test.Errorf("after the remake panicked Run returned %v (ended: %v), want an error", err, ended)
	}
}

// ShowWhyItStopped says "Could not start" until Run has drawn a frame. A page that runs its
// program again once the first run stopped (Stop, the page's screen shown again) and fails to set
// it up this time has not started it: the first run's frames must not make it read "Stopped".
func TestASecondRunThatCannotStartSaysItCouldNotStart(test *testing.T) {
	test.Skip("hunter: drewAFrame is package-wide and never reset, so after one run has drawn, a later run that fails before its first frame is shown as \"Stopped:\" (severity 1, regression 724eff7)")
	drew := drewAFrame.Load()
	test.Cleanup(func() { drewAFrame.Store(drew) })
	_, returned := runWithWebGL(test, func() { Stop() }, func() {})
	js.Global().Call("deliverFrames")
	if err, ended := runReturned(returned); !ended || err != nil {
		test.Fatalf("the first run ended with %v (ended: %v)", err, ended)
	}
	body := js.Global().Get("Object").New()
	js.Global().Get("document").Set("body", body)
	ShowWhyItStopped(WebGL2Missing) // the second run's setup failed
	if shown := body.Get("textContent").String(); shown != "Could not start: "+WebGL2Missing.Error() {
		test.Errorf("the page shows %q for a run that never drew", shown)
	}
}
