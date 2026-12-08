//go:build js && wasm

package browser

import (
	"errors"
	"fmt"
	"strings"
	"syscall/js"
	"testing"
	"time"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/window"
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

// A frame that panics ends Run with an error the program can show its visitor, instead of ending
// the program inside the browser's callback, where Run never returns and the page stays blank.
func TestAFrameThatPanicsEndsRunWithFramePanicked(test *testing.T) {
	returned := runOnFakePage(test, func() error { panic("the drawing fell over") })
	js.Global().Call("deliverFrames")
	select {
	case err := <-returned:
		if !errors.Is(err, FramePanicked) || !strings.Contains(err.Error(), "the drawing fell over") {
			test.Errorf("Run returned %v, want browser.frame-panicked with the panic's value", err)
		}
	case <-time.After(time.Second):
		test.Fatal("Run had not returned a second after a frame panicked")
	}
	if listeners := js.Global().Get("pageListeners").Length(); listeners != 0 {
		test.Errorf("%d listeners left on the page after Run ended", listeners)
	}
}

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
// browser's webglcontextrestored event rather than from a frame. A panic there ends Run as a
// frame's does, so the page can say why, with nothing of it left on the page: the animation frame
// it had asked for is called off, and its listeners are gone, so no later frame or event calls
// into a program that has stopped. Escaping, the panic would end the program inside the browser's
// callback, Run would never return and the page would stay blank.
func TestARunEndedByARemakesPanicLeavesNoFrameOrListener(test *testing.T) {
	webgl, returned := runWithWebGL(test, func() {}, func() {})
	webgl.OnRestored(func() { panic("the new renderer fell over") })
	if pending := js.Global().Get("pendingFrames").Length(); pending == 0 {
		test.Fatal("Run asked for no first frame")
	}
	if panicked := caught(func() { sendToPage("webglcontextrestored", js.Global().Get("Object").New()) }); panicked != nil {
		test.Fatalf("the remake's panic escaped the page's event: %v", panicked)
	}
	if err, ended := runReturned(returned); !ended || !errors.Is(err, RemakePanicked) {
		test.Fatalf("Run returned %v (ended: %v), want browser.remake-panicked", err, ended)
	}
	if pending := js.Global().Get("pendingFrames").Length(); pending != 0 {
		test.Errorf("%d animation frames are still asked for after Run ended", pending)
	}
	if listeners := js.Global().Get("pageListeners").Length(); listeners != 0 {
		test.Errorf("%d listeners are left on the page after Run ended", listeners)
	}
}

// A page that runs its program again after the first run stopped with an error (its renderers
// could not be made again, the page offering to start over) and fails to set it up this time has
// not started it either: "Could not start", as after a first run that stopped well.
func TestARunAfterOneThatFailedThenCannotStartSaysItCouldNotStart(test *testing.T) {
	webgl, returned := runWithWebGL(test, func() {}, func() {})
	js.Global().Call("deliverFrames") // the first run draws
	webgl.OnRestored(func() { panic("the new renderer fell over") })
	sendToPage("webglcontextrestored", js.Global().Get("Object").New())
	if err, ended := runReturned(returned); !ended || !errors.Is(err, RemakePanicked) {
		test.Fatalf("the first run ended with %v (ended: %v), want browser.remake-panicked", err, ended)
	}
	body := js.Global().Get("Object").New()
	js.Global().Get("document").Set("body", body)
	ShowWhyItStopped(WebGL2Missing) // the second run's setup failed
	if shown := body.Get("textContent").String(); shown != "Could not start: "+WebGL2Missing.Error() {
		test.Errorf("the page shows %q for a run that never drew", shown)
	}
}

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
