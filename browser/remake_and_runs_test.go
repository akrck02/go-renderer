//go:build js && wasm

package browser

import (
	"errors"
	"syscall/js"
	"testing"
)

// Hunter q, round 110: Run ended from outside a frame (a remake that panicked), and a page that
// runs its program twice.

// A remake that panics ends Run with nothing of it left on the page: the animation frame it had
// asked for is called off, and its listeners are gone, so no later frame or event calls into a
// program that has stopped.
func TestARunEndedByARemakesPanicLeavesNoFrameOrListener(test *testing.T) {
	webgl, returned := runWithWebGL(test, func() {}, func() {})
	webgl.OnRestored(func() { panic("the new renderer fell over") })
	if pending := js.Global().Get("pendingFrames").Length(); pending == 0 {
		test.Fatal("Run asked for no first frame")
	}
	sendToPage("webglcontextrestored", js.Global().Get("Object").New())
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
	test.Skip("hunter: drewAFrame is reset only by a Run that ends without an error, so after a run that drew and then failed, a later setup failure before Run reads \"Stopped:\" (severity 1, regression b5194ef)")
	drew := drewAFrame.Load()
	test.Cleanup(func() { drewAFrame.Store(drew) })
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
