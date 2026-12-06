package frameloop

import (
	"testing"
	"time"

	"github.com/akrck02/go-renderer/window"
)

// Hunter q, round 102: b9bda17's rule that a frame asked for shortestWait or more ahead is a
// wait, and requests made from both Update and Draw.

// askingApplication is a program on demand that counts its steps and asks for its next frame
// from Update and from Draw, each after its own delay when it has one.
func askingApplication(updates *int, fromUpdate, fromDraw *time.Duration) *window.Application {
	app := onDemandApplication(updates)
	app.Update = func(app *window.Application, _ float64) error {
		*updates++
		if *fromUpdate >= 0 {
			app.Input.RequestFrame(*fromUpdate)
		}
		return nil
	}
	app.Draw = func(app *window.Application) error {
		if *fromDraw >= 0 {
			app.Input.RequestFrame(*fromDraw)
		}
		return nil
	}
	return app
}

// noRequest marks a callback that asks for no frame.
const noRequest = time.Duration(-1)

// An animation that slows down asks for frames ever further apart: one asked for just under
// shortestWait ahead is owed its time, as every frame of an animation is, and one just over is a
// wait, answered with one step, as the frame rule says (window.Options.DrawOnDemand).
func TestAFrameAskedForJustUnderAWaitIsOwedItsTimeAndJustOverIsNot(test *testing.T) {
	for _, check := range []struct {
		delay time.Duration
		least int
		most  int
	}{
		{shortestWait - time.Millisecond, 4, 6}, // one of its six steps borrowed by the frame before
		{shortestWait + time.Millisecond, 1, 1},
	} {
		updates := 0
		fromUpdate, fromDraw := check.delay, noRequest
		app := askingApplication(&updates, &fromUpdate, &fromDraw)
		clock := stoppedClock(1.0 / 60)
		onDemandFrame(test, clock, app, 0)
		updates = 0
		onDemandFrame(test, clock, app, check.delay)
		if updates < check.least || updates > check.most {
			test.Errorf("a frame asked for %v ahead ran %d steps, want %d to %d", check.delay, updates, check.least, check.most)
		}
	}
}

// A program that asks for a frame from Update and from Draw (a caret's blink from one, an
// animation from the other) is owed the time of the nearer request, whichever callback made it.
func TestRequestsFromUpdateAndDrawCountByTheNearer(test *testing.T) {
	for _, check := range []struct {
		name                 string
		fromUpdate, fromDraw time.Duration
	}{
		{"a blink from Update, an animation from Draw", 500 * time.Millisecond, 0},
		{"an animation from Update, a blink from Draw", 0, 500 * time.Millisecond},
	} {
		updates := 0
		fromUpdate, fromDraw := check.fromUpdate, check.fromDraw
		app := askingApplication(&updates, &fromUpdate, &fromDraw)
		clock := stoppedClock(1.0 / 60)
		onDemandFrame(test, clock, app, 0)
		updates = 0
		onDemandFrame(test, clock, app, framesTwentyASecond)
		if updates < 2 {
			test.Errorf("%s: the next frame, %v later, ran %d steps, want the 3 its time holds", check.name, framesTwentyASecond, updates)
		}
	}
}
