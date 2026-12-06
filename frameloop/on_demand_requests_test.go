package frameloop

import (
	"testing"
	"time"

	"github.com/akrck02/go-renderer/window"
)

// Hunter q, round 99: programs on demand that ask for frames in other ways than from Update,
// once, or for later, since 3d76ba0 owes no time to a frame that answers only input.

// framesTwentyASecond is the time between frames of a slow device, 20 frames a second.
const framesTwentyASecond = 50 * time.Millisecond

// onDemandFrame runs one frame of a program on demand the way the backends do (windowloop,
// browser, android): the steps (StepFrame), then the drawing, a look at what it asked for
// (NoteFrameRequest), then the loop takes the program's frame request. waited is the time since the last frame, without sleeping through it. It returns
// whether the program asked for another frame.
func onDemandFrame(test *testing.T, clock *Clock, app *window.Application, waited time.Duration) bool {
	test.Helper()
	clock.previous = clock.previous.Add(-waited)
	if _, err := StepFrame(clock, app, false); err != nil {
		test.Fatal(err)
	}
	if app.Draw != nil {
		if err := app.Draw(app); err != nil {
			test.Fatal(err)
		}
		NoteFrameRequest(clock, app)
	}
	_, asked := app.Input.Feed().TakeFrameRequest()
	return asked
}

// onDemandApplication is a program on demand that counts its update steps.
func onDemandApplication(updates *int) *window.Application {
	app := countingApplication(updates)
	app.DrawOnDemand = true
	return app
}

// An animation on demand that asks for its next frame while drawing (Draw may, as Update may:
// both have the application's input) keeps the clock's pace, as one asking from Update does: at
// 20 frames a second, three steps a frame.
func TestAnAnimationAskingForFramesFromDrawKeepsTheClocksPace(test *testing.T) {
	const frames = 20
	updates := 0
	app := onDemandApplication(&updates)
	app.Draw = func(app *window.Application) error {
		app.Input.RequestFrame(0) // the lamp never stops
		return nil
	}
	clock := stoppedClock(1.0 / 60)
	onDemandFrame(test, clock, app, 0)
	updates = 0
	for range frames {
		onDemandFrame(test, clock, app, framesTwentyASecond)
	}
	if wanted := 3 * frames; updates < wanted-3 {
		test.Errorf("%d frames of %v ran %d steps, want about %d", frames, framesTwentyASecond, updates, wanted)
	}
}

// A program on demand that asks for one frame (something settles into place on the next) is owed
// the time until it; once it stops asking, the press after an idle runs one step.
func TestAProgramThatAsksOnceIsOwedThatFrameAndThenWaits(test *testing.T) {
	updates := 0
	asking := true
	app := onDemandApplication(&updates)
	app.Update = func(app *window.Application, _ float64) error {
		updates++
		if asking {
			app.Input.RequestFrame(0)
			asking = false
		}
		return nil
	}
	clock := stoppedClock(1.0 / 60)
	if !onDemandFrame(test, clock, app, 0) {
		test.Fatal("the program's request was lost")
	}
	updates = 0
	onDemandFrame(test, clock, app, 100*time.Millisecond)
	if updates < 5 {
		test.Errorf("the frame asked for 100 ms later ran %d steps, want the 5 or 6 its time holds", updates)
	}
	updates = 0
	onDemandFrame(test, clock, app, idle)
	if updates != 1 {
		test.Errorf("the press after %v idle ran %d steps, want 1", idle, updates)
	}
}

// longUpdate is an update step that takes long (a level loaded, a large layout).
const longUpdate = 100 * time.Millisecond

// Input that arrives while a long update step runs, in a program that asked for no frame, is
// answered by one step: the time the step took was not time anything moved.
func TestInputDuringALongUpdateIsAnsweredByOneStep(test *testing.T) {
	updates := 0
	app := onDemandApplication(&updates)
	slow := true
	clock := stoppedClock(1.0 / 60)
	app.Update = func(*window.Application, float64) error {
		updates++
		if slow {
			clock.previous = clock.previous.Add(-longUpdate) // the step's time passes, without sleeping through it
			slow = false
		}
		return nil
	}
	onDemandFrame(test, clock, app, idle) // the press that starts the long step
	updates = 0
	onDemandFrame(test, clock, app, 0) // the press that came during it
	if updates != 1 {
		test.Errorf("input during a %v step was answered by %d steps, want 1", longUpdate, updates)
	}
}

// An animation that ends (a panel that slid open) stops asking for frames: the press after the
// next idle runs one step, not the wait's.
func TestAfterAnAnimationEndsAnIdleIsNotOwed(test *testing.T) {
	const animationSteps = 10
	updates := 0
	app := onDemandApplication(&updates)
	app.Update = func(app *window.Application, _ float64) error {
		updates++
		if updates < animationSteps {
			app.Input.RequestFrame(0)
		}
		return nil
	}
	clock := stoppedClock(1.0 / 60)
	for frame := 0; onDemandFrame(test, clock, app, 20*time.Millisecond); frame++ {
		if frame > 4*animationSteps {
			test.Fatal("the animation never stopped asking")
		}
	}
	before := updates
	onDemandFrame(test, clock, app, idle)
	if ran := updates - before; ran != 1 {
		test.Errorf("the press %v after the animation ended ran %d steps, want 1", idle, ran)
	}
}

// caretBlink is how long a caret stays on, or off.
const caretBlink = 500 * time.Millisecond

// A program on demand that asks for a frame later, with nothing moving until then (a caret's
// blink, a tooltip due: RequestFrame's own examples), is not owed the wait: the frame that blinks
// runs one step, as the press after an idle does, not a quarter of a second's.
func TestAFrameAskedForLaterIsNotOwedTheWait(test *testing.T) {
	updates := 0
	app := onDemandApplication(&updates)
	app.Update = func(app *window.Application, _ float64) error {
		updates++
		app.Input.RequestFrame(caretBlink)
		return nil
	}
	clock := stoppedClock(1.0 / 60)
	onDemandFrame(test, clock, app, 0)
	updates = 0
	onDemandFrame(test, clock, app, caretBlink)
	if updates != 1 {
		test.Errorf("the blink %v later ran %d steps, want 1", caretBlink, updates)
	}
}

// A wait asked for again and again (a caret blinks every half second as long as its field has
// the focus) is still a wait: every blink runs one step. Repeating cannot tell a slow animation
// from it, so the window's docs send slow animations to ask sooner instead.
func TestAWaitAskedForAgainAndAgainRunsOneStepEachTime(test *testing.T) {
	const blinks = 5
	updates := 0
	app := onDemandApplication(&updates)
	app.Update = func(app *window.Application, _ float64) error {
		updates++
		app.Input.RequestFrame(caretBlink)
		return nil
	}
	clock := stoppedClock(1.0 / 60)
	onDemandFrame(test, clock, app, 0)
	for blink := range blinks {
		updates = 0
		onDemandFrame(test, clock, app, caretBlink)
		if updates != 1 {
			test.Errorf("blink %d ran %d steps, want 1", blink, updates)
		}
	}
}
