//go:build js && wasm

package browser

import (
	"errors"
	"strings"
	"syscall/js"
	"testing"
	"time"

	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/window"
)

// liveDensityHandlers counts the media-query handlers still listening.
func liveDensityHandlers() int {
	lists, live := js.Global().Get("mediaQueries"), 0
	for index := range lists.Length() {
		live += lists.Index(index).Get("handlers").Length()
	}
	return live
}

// Each density change asks a new media query for the next; several changes in a row must each
// reach the buffer, with one handler listening at a time and none once the canvas is let go.
func TestSeveralDensityChangesInARowEachReachTheBuffer(test *testing.T) {
	element := fakePage(test)
	canvas, state := &Canvas{element: element, changed: func() {}}, input.NewState()
	canvas.Attach(state)
	for _, density := range []float64{2, 3, 1.5} {
		js.Global().Call("changeDensity", density)
		if want := int(400 * density); element.Get("width").Int() != want || state.FramebufferWidth != want {
			test.Errorf("at density %v the buffer is %d wide, the input says %d; want %d",
				density, element.Get("width").Int(), state.FramebufferWidth, want)
		}
		if live := liveDensityHandlers(); live != 1 {
			test.Errorf("at density %v, %d density handlers listen; want 1", density, live)
		}
	}
	canvas.Detach()
	if live := liveDensityHandlers(); live != 0 {
		test.Errorf("after Detach %d density handlers still listen", live)
	}
}

// runOnFakePage starts Run on the fake page and waits until its loop runs.
func runOnFakePage(test *testing.T, drawFrame func() error) chan error {
	test.Helper()
	element := fakePage(test)
	canvas := &Canvas{element: element, changed: func() {}}
	app := &window.Application{Options: window.Options{DrawOnDemand: true}}
	returned := make(chan error, 1)
	go func() { returned <- Run(canvas, app, drawFrame) }()
	waitForLoop(test)
	return returned
}

// waitForRun waits for Run to return.
func waitForRun(test *testing.T, returned chan error, what string) {
	test.Helper()
	select {
	case err := <-returned:
		if err != nil {
			test.Fatal(err)
		}
	case <-time.After(time.Second):
		test.Fatalf("Run had not returned a second after %s", what)
	}
}

// Stop called from inside a frame makes that frame the last: no other frame is drawn or asked for.
func TestStopFromInsideAFrameMakesItTheLast(test *testing.T) {
	frames := 0
	returned := runOnFakePage(test, func() error {
		frames++
		Stop()
		return nil
	})
	js.Global().Call("deliverFrames")
	waitForRun(test, returned, "a Stop inside a frame")
	if frames != 1 {
		test.Errorf("drew %d frames, want the one that stopped", frames)
	}
	if pending := js.Global().Get("pendingFrames").Length(); pending != 0 {
		test.Errorf("%d frames asked for after the last", pending)
	}
}

// Stop twice draws one last frame, and the frame the browser was asked for before is called off.
func TestStopTwiceDrawsOneLastFrame(test *testing.T) {
	frames := 0
	returned := runOnFakePage(test, func() error { frames++; return nil })
	if pending := js.Global().Get("pendingFrames").Length(); pending != 1 {
		test.Fatalf("Run asked for %d frames, want its first", pending)
	}
	Stop()
	Stop()
	waitForRun(test, returned, "two Stops")
	if frames != 1 {
		test.Errorf("drew %d frames, want the last one only", frames)
	}
	if pending := js.Global().Get("pendingFrames").Length(); pending != 0 {
		test.Errorf("the frame asked for before Stop is still pending (%d)", pending)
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
