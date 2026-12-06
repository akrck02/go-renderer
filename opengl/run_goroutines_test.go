package opengl_test

import (
	"os"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/opengl"
	"github.com/akrck02/go-renderer/window"
	"github.com/akrck02/go-renderer/windowloop"
)

// Hunter q, round 93: a window that runs and closes, again and again, while another goroutine
// wakes it, as a program whose downloads finish in the background does.

// framesBeforeStopping is how many frames each window draws before its program stops it.
const framesBeforeStopping = 3

// goroutineSettleWait is how long goroutines that are ending are given to end.
const goroutineSettleWait = 2 * time.Second

// TestAWindowRunWhileAnotherGoroutineWakesItLeavesNoGoroutineBehind runs three windows one after
// another while Wake is called without pause from another goroutine, before, during and after
// each: Wake promises to be safe at any time, and a program that opens a window more than once
// must not gather goroutines.
func TestAWindowRunWhileAnotherGoroutineWakesItLeavesNoGoroutineBehind(test *testing.T) {
	if os.Getenv("GO_RENDERER_SCREEN_TESTS") == "" {
		test.Skip("opens windows: run with GO_RENDERER_SCREEN_TESTS=1 (under xvfb-run)")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	before := runtime.NumGoroutine()

	stopWaking := wakeWithoutPause()
	defer stopWaking() // also when a window cannot open and the test is skipped
	for range 3 {
		runStoppingWindow(test)
	}
	stopWaking()

	if after := settledGoroutines(before); after > before {
		test.Errorf("%d goroutines ran before the windows and %d after they closed", before, after)
	}
}

// wakeWithoutPause calls Wake from another goroutine until the returned function is called,
// which waits for it to end.
func wakeWithoutPause() (stop func()) {
	stopping, waking := make(chan struct{}), sync.WaitGroup{}
	waking.Go(func() {
		for {
			select {
			case <-stopping:
				return
			default:
				windowloop.Wake()
			}
		}
	})
	var once sync.Once
	return func() {
		once.Do(func() { close(stopping); waking.Wait() })
	}
}

// runStoppingWindow runs a window that stops itself after a few frames.
func runStoppingWindow(test *testing.T) {
	frames := 0
	app := &window.Application{Options: window.Options{Title: "goroutines", Width: 200, Height: 150}, Input: input.NewState()}
	app.Draw = func(app *window.Application) error {
		frames++
		app.Stop = frames >= framesBeforeStopping
		return nil
	}
	if err := (&opengl.Window{}).Run(app); err != nil {
		test.Skip("no window: ", err)
	}
}

// settledGoroutines is how many goroutines run once those ending have had time to end.
func settledGoroutines(wanted int) int {
	deadline := time.Now().Add(goroutineSettleWait)
	for runtime.NumGoroutine() > wanted && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	return runtime.NumGoroutine()
}
