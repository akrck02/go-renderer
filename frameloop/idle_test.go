package frameloop

import (
	"testing"
	"time"

	"github.com/akrck02/go-renderer/window"
)

// idle is a wait for input long enough that, owed, it would run the most steps a frame catches up.
const idle = 400 * time.Millisecond

// A program that draws on demand and asked for no frame has nothing moving while it waits: the
// frame that answers the next press runs one step, where owing the wait ran a quarter of a
// second's (14 at 60 a second), and an interface built in each step was built 14 times for it.
func TestTheFirstFrameAfterAnIdleOnDemandRunsOneStep(test *testing.T) {
	updates := 0
	app := countingApplication(&updates)
	app.DrawOnDemand = true
	clock := NewClock(1.0 / 60)
	if _, err := StepFrame(clock, app, false); err != nil {
		test.Fatal(err)
	}
	clock.previous = clock.previous.Add(-idle) // the wait, without sleeping through it
	updates = 0
	if _, err := StepFrame(clock, app, false); err != nil {
		test.Fatal(err)
	}
	if updates != 1 {
		test.Errorf("the frame after %v idle ran %d steps, want 1", idle, updates)
	}
}

// A program on demand that asked for its next frame is moving: the time until that frame is
// owed to it, as to a continuous program, so it keeps the clock's pace.
func TestAFrameOnDemandThatWasAskedForIsOwedTheTimeThatPassed(test *testing.T) {
	updates := 0
	app := countingApplication(&updates)
	app.DrawOnDemand = true
	app.Update = func(*window.Application, float64) error {
		updates++
		app.Input.RequestFrame(0) // something eases into place
		return nil
	}
	clock := NewClock(1.0 / 60)
	if _, err := StepFrame(clock, app, false); err != nil {
		test.Fatal(err)
	}
	clock.previous = clock.previous.Add(-100 * time.Millisecond)
	updates = 0
	if _, err := StepFrame(clock, app, false); err != nil {
		test.Fatal(err)
	}
	if updates < 5 {
		test.Errorf("the frame asked for 100 ms later ran %d steps, want the 5 or 6 its time holds", updates)
	}
}

// The clock looks for a request when a frame's steps end, before the frame is drawn: a program
// that asks for its next frame only from Draw gets that frame, but the wait before it counts as
// idle, so it runs one step a frame and its pace follows the frame rate. The window's Draw and
// DrawOnDemand docs say to ask from Update; this test keeps that warning true.
func TestAFrameAskedForOnlyWhileDrawingRunsOneStep(test *testing.T) {
	updates := 0
	app := countingApplication(&updates)
	app.DrawOnDemand = true
	clock := NewClock(1.0 / 60)
	if _, err := StepFrame(clock, app, false); err != nil {
		test.Fatal(err)
	}
	app.Input.RequestFrame(0) // what Draw would do, after the frame's steps
	clock.previous = clock.previous.Add(-100 * time.Millisecond)
	updates = 0
	if _, err := StepFrame(clock, app, false); err != nil {
		test.Fatal(err)
	}
	if updates != 1 {
		test.Errorf("the frame asked for from Draw ran %d steps, want 1", updates)
	}
}
