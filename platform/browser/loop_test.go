//go:build js && wasm

package browser

import (
	"syscall/js"
	"testing"
	"time"

	"github.com/akrck02/go-renderer/window"
)

// Stop ends the loop "after one more frame, so that Run returns". A hidden tab gives no animation
// frames, so a Stop while the page is hidden never ends Run: the program cannot leave, and its
// listeners stay on the page (keys still reach a program that was told to stop).
func TestStopEndsTheLoopWhileThePageIsHidden(test *testing.T) {
	element := fakePage(test)
	canvas := &Canvas{element: element, changed: func() {}}
	app := &window.Application{Options: window.Options{DrawOnDemand: true}}
	returned := make(chan error, 1)
	go func() { returned <- Run(canvas, app, func() error { return nil }) }()
	waitForLoop(test)
	Stop()
	select {
	case <-returned:
	case <-time.After(time.Second):
		test.Fatal("Run had not returned a second after Stop, with the page hidden")
	}
}

// stepThatNeverComesDue is a fixed step, in seconds, longer than any test: a frame after the
// first finds its borrowed step still owed, however slowly a loaded machine delivers it.
const stepThatNeverComesDue = 3600

// With frames delivered, Stop ends Run after one more frame and takes every listener off the
// page; Wake and Stop after that do nothing.
func TestStopEndsTheLoopAndLeavesThePageAsItFoundIt(test *testing.T) {
	element := fakePage(test)
	canvas := &Canvas{element: element, changed: func() {}}
	app := &window.Application{Options: window.Options{DrawOnDemand: true, FixedStepSeconds: stepThatNeverComesDue}}
	frames := 0
	returned := make(chan error, 1)
	go func() { returned <- Run(canvas, app, func() error { frames++; return nil }) }()
	waitForLoop(test)
	js.Global().Call("deliverFrames")
	Stop()
	js.Global().Call("deliverFrames")
	select {
	case err := <-returned:
		if err != nil {
			test.Fatal(err)
		}
	case <-time.After(time.Second):
		test.Fatal("Run had not returned a second after Stop and a frame")
	}
	if left := js.Global().Get("pageListeners").Length(); left != 0 {
		test.Errorf("%d listeners are left on the page", left)
	}
	if observers := js.Global().Get("pageObservers").Length(); observers != 0 {
		test.Errorf("%d size observers are left on the page", observers)
	}
	Wake()
	Stop()
	if pending := js.Global().Get("pendingFrames").Length(); pending != 0 {
		test.Errorf("Wake and Stop after the loop ended asked for %d frames", pending)
	}
	if frames != 1 { // the one Stop asked for comes before the next step is due (an hour), and would repeat it
		test.Errorf("drew %d frames, want 1: the first, its step borrowed", frames)
	}
}

// waitForLoop waits until Run has started its loop.
func waitForLoop(test *testing.T) {
	test.Helper()
	for deadline := time.Now().Add(time.Second); currentLoop() == nil; {
		if time.Now().After(deadline) {
			test.Fatal("Run did not start its loop")
		}
		time.Sleep(time.Millisecond)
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

// A frame of a running program, its update step, its drawing and the page's requests answered,
// allocates nothing of the loop's own: the garbage collector's pauses would show as dropped
// frames.
func TestAFrameOfTheLoopAllocatesNothing(test *testing.T) {
	runWithWebGL(test, func() {}, func() {})
	loop := currentLoop()
	loop.frame() // the first frame makes what the loop keeps
	if allocations := testing.AllocsPerRun(50, loop.frame); allocations != 0 {
		test.Errorf("a frame allocated %v times", allocations)
	}
	Stop()
}
