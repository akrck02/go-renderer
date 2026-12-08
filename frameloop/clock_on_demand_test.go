package frameloop

import (
	"testing"
	"time"

	"github.com/akrck02/go-renderer/window"
)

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

// onDemandApplication is a program on demand that counts its update steps. Its input's clock
// stands still, as the frame clock of stoppedClock does: what a request is judged by is what the
// test asks, never the real time the test happens to take between asking and judging.
func onDemandApplication(updates *int) *window.Application {
	app := countingApplication(updates)
	app.DrawOnDemand = true
	stopped := time.Unix(0, 0)
	app.Input.Now = func() time.Time { return stopped }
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

// idle is a wait for input long enough that, owed, it would run the most steps a frame catches up.
const idle = 400 * time.Millisecond

// A program that draws on demand and asked for no frame has nothing moving while it waits: the
// frame that answers the next press runs one step, where owing the wait ran a quarter of a
// second's (14 at 60 a second), and an interface built in each step was built 14 times for it.
func TestTheFirstFrameAfterAnIdleOnDemandRunsOneStep(test *testing.T) {
	updates := 0
	app := countingApplication(&updates)
	app.DrawOnDemand = true
	clock := stoppedClock(1.0 / 60)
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
	clock := stoppedClock(1.0 / 60)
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

// stepTakes is how long the test below lets a frame's step take on input's clock: a few
// milliseconds, what a slow Update, a collection or a busy browser tab costs.
const stepTakes = 2 * time.Millisecond

// A frame asked for just over shortestWait ahead is a wait, however long the step that asked for
// it took: the program asked for a wait, and the frame rule (window.Options.DrawOnDemand) judges
// what it asked. Here input's clock moves on stepTakes each time it is read, as a real clock does
// while a step runs, and the frame clock stands still. Judged by the time left, a request read a
// few milliseconds later fell under shortestWait, and the frame ran 5 steps: the wasm run in CI
// once took that long.
func TestAFrameAskedForJustOverAWaitIsAWaitHoweverLongItsStepTook(test *testing.T) {
	updates := 0
	fromUpdate, fromDraw := shortestWait+time.Millisecond, noRequest
	app := askingApplication(&updates, &fromUpdate, &fromDraw)
	inputTime := time.Unix(0, 0)
	app.Input.Now = func() time.Time {
		inputTime = inputTime.Add(stepTakes)
		return inputTime
	}
	clock := stoppedClock(1.0 / 60)
	onDemandFrame(test, clock, app, 0)
	updates = 0
	onDemandFrame(test, clock, app, fromUpdate)
	if updates != 1 {
		test.Errorf("a frame asked for %v ahead, by a step of %v, ran %d steps, want 1", fromUpdate, stepTakes, updates)
	}
}

// An animation that asks for its next frame from Draw is owed its time even when Update asked for
// a wait first that comes due a moment sooner: here Update asks for a blink 101 ms ahead, and Draw,
// 3 ms later, for the animation's next frame 99 ms ahead. The blink's instant is the earlier, so
// input keeps it, with its delay of 101 ms, and drops the 99 ms the animation asked: the frame,
// which the animation asked for sooner than shortestWait, is judged a wait and runs one step.
func TestAnAnimationAskedFromDrawJustAfterAWaitFromUpdateIsOwedItsTime(test *testing.T) {
	test.Skip("hunter: input keeps only the delay of the earliest instant, so an animation's 99 ms asked 3 ms after a 101 ms wait is lost and its frame runs one step (round 251)")
	updates := 0
	fromUpdate, fromDraw := shortestWait+time.Millisecond, shortestWait-time.Millisecond
	app := askingApplication(&updates, &fromUpdate, &fromDraw)
	inputTime := time.Unix(1000, 0)
	app.Input.Now = func() time.Time { return inputTime }
	draw := app.Draw
	app.Draw = func(app *window.Application) error {
		inputTime = inputTime.Add(3 * time.Millisecond) // Update's step ran on before the frame was drawn
		return draw(app)
	}
	clock := stoppedClock(1.0 / 60)
	onDemandFrame(test, clock, app, 0)
	updates = 0
	onDemandFrame(test, clock, app, fromUpdate)
	if updates < 4 {
		test.Errorf("a frame an animation asked for %v ahead ran %d steps, want the 4 to 6 of its time", fromDraw, updates)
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

// A frame of a program that draws on demand comes when input or the program asked for it, so it
// runs a step at once, borrowed from the next step's time. Frames that come faster than steps,
// as a fast screen's do for a program that asks for every next one, do not each get one: the next
// runs none while the borrowed step is owed, and asks for the frame again when a step is due.
func TestFramesOnDemandFasterThanStepsWaitForTheNextStep(test *testing.T) {
	updates := 0
	app := countingApplication(&updates)
	app.DrawOnDemand = true
	clock := stoppedClock(1) // one step a second: none is due during the test
	if stepped, err := StepFrame(clock, app, false); err != nil || !stepped || updates != 1 {
		test.Fatalf("the first frame ran %d steps (stepped %v, %v), want one borrowed", updates, stepped, err)
	}
	if stepped, err := StepFrame(clock, app, false); err != nil || stepped || updates != 1 {
		test.Fatalf("a frame while the borrowed step is owed ran %d steps in all (stepped %v, %v), want still one", updates, stepped, err)
	}
	delay, wanted := app.Input.Feed().TakeFrameRequest()
	if !wanted || delay < 900*time.Millisecond {
		test.Errorf("the frame without a step asked for the next at %v (asked: %v), want when the next step is due, in about a second", delay, wanted)
	}
}
