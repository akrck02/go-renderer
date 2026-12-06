package android

import (
	"testing"
	"time"

	"github.com/akrck02/go-renderer/frameloop"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/window"
)

// A continuous program (DrawOnDemand off) whose frames all repeat the last picture is still held
// to the cap: the drawing thread wants a frame at every turn, so without the cap it would run
// frames, each with its work, as fast as the processor allows. The turns follow
// the loop's own rule: sleep for wait, then begin a frame if the cap lets it.
func TestAFrameThatRepeatsTheLastStillCountsTowardTheCap(test *testing.T) {
	const framesPerSecond = 60
	const mostTurns = 10_000
	limit := frameCap{interval: time.Second / framesPerSecond}
	now := time.Unix(0, 0)
	end := now.Add(time.Second)
	frames := 0
	for turn := 0; turn < mostTurns && now.Before(end); turn++ {
		if limit.begin(now) {
			frames++ // the frame runs; the picture is unchanged, so nothing is painted
		}
		now = now.Add(max(limit.wait(now), 0))
	}
	if frames > framesPerSecond+1 {
		test.Errorf("%d frames in a second at a cap of %d frames a second", frames, framesPerSecond)
	}
}

// A frame may begin once a whole interval has passed since the last one began, not before.
func TestAFrameBeginsOnlyAnIntervalAfterTheLast(test *testing.T) {
	limit := frameCap{interval: 10 * time.Millisecond}
	start := time.Unix(100, 0)
	if !limit.begin(start) {
		test.Fatal("the first frame may not begin")
	}
	if limit.begin(start.Add(9 * time.Millisecond)) {
		test.Error("a frame began 9 ms after the last, at a 10 ms interval")
	}
	if !limit.begin(start.Add(10 * time.Millisecond)) {
		test.Error("a frame could not begin a whole interval after the last")
	}
}

// fakeClock steps as frameloop.Clock does, on a time the test moves instead of the real one, so
// a loaded machine cannot make a step late.
type fakeClock struct {
	now, previous time.Time
	accumulated   time.Duration
	steps         int
}

const fakeStep = time.Second / 60

func (clock *fakeClock) Steps() int { return clock.steps }

func (clock *fakeClock) UntilNextStep() time.Duration {
	return max(fakeStep-clock.accumulated-clock.now.Sub(clock.previous), 0)
}

func (clock *fakeClock) Advance(app *window.Application) error {
	clock.accumulated += clock.now.Sub(clock.previous)
	clock.previous = clock.now
	for clock.accumulated >= fakeStep {
		clock.accumulated -= fakeStep
		clock.steps++
		if err := app.Update(app, fakeStep.Seconds()); err != nil {
			return err
		}
	}
	return nil
}

// BorrowStepOwingAtMost runs a step taken from the next ones' time, unless more than mostOwedSeconds
// is owed already, as frameloop.Clock's does.
func (clock *fakeClock) BorrowStepOwingAtMost(app *window.Application, mostOwedSeconds float64) error {
	if -clock.accumulated.Seconds() > mostOwedSeconds {
		return nil
	}
	clock.accumulated -= fakeStep
	clock.steps++
	return app.Update(app, fakeStep.Seconds())
}

// ForgiveDebtLongerThanAStep forgets the steps owed when they are more than one, as
// frameloop.Clock's does; that one also counts them against later drags, which no test here has.
func (clock *fakeClock) ForgiveDebtLongerThanAStep() {
	if -clock.accumulated > fakeStep {
		clock.accumulated = 0
	}
}

// NextFrameAnswersInput is a no-op: no program here has input, so none waits for it.
func (clock *fakeClock) NextFrameAnswersInput(bool) {}

// runFrames runs the drawing thread's frames for a while of the fake clock's time, as its loop
// does: a frame begins when the cap lets it, and runs its update steps; between frames, the loop
// sleeps until the cap lets the next one. It returns the updates and the frames.
func runFrames(test *testing.T, framesPerSecond int, onDemand bool, length time.Duration) (updates, frames int) {
	test.Helper()
	app := &window.Application{Options: window.Options{DrawOnDemand: onDemand}}
	app.Update = func(*window.Application, float64) error { updates++; return nil }
	start := time.Unix(0, 0)
	clock := &fakeClock{now: start, previous: start}
	limit := frameCap{interval: time.Second / time.Duration(framesPerSecond)}
	for clock.now.Sub(start) < length {
		if !limit.begin(clock.now) {
			clock.now = clock.now.Add(limit.wait(clock.now))
			continue
		}
		frames++
		if _, err := frameloop.StepFrame(clock, app, false); err != nil {
			test.Fatal(err)
		}
	}
	return updates, frames
}

// A program that draws continuously runs as many update steps as the time requires, whatever the
// cap: at 30, 60 or 120 frames a second, half a second is 30 steps of 1/60 of a second, as on the
// desktop and in the browser. One step a frame ran 15 at a cap of 30, and 60 at a cap of 120.
func TestAContinuousProgramsPaceFollowsTheClockAtEveryCap(test *testing.T) {
	for _, framesPerSecond := range []int{30, 60, 120} {
		if updates, _ := runFrames(test, framesPerSecond, false, 500*time.Millisecond); updates < 29 || updates > 30 {
			test.Errorf("at a cap of %d: %d update steps in half a second, want 30", framesPerSecond, updates)
		}
	}
}

// A program that draws on demand and animates asks for every next frame, and its pace follows
// the clock too, as everywhere: half a second is 30 steps at 30 or 120 frames a second, and one
// more when its first frame borrowed one from the next step's time. One step a frame ran 15 and 60.
func TestAnAnimatingProgramOnDemandFollowsTheClockAtEveryCap(test *testing.T) {
	for _, framesPerSecond := range []int{30, 120} {
		if updates, _ := runFrames(test, framesPerSecond, true, 500*time.Millisecond); updates < 29 || updates > 31 {
			test.Errorf("at a cap of %d: %d update steps in half a second, want 30", framesPerSecond, updates)
		}
	}
}

// size is a width and a height in pixels.
type size struct{ width, height int }

// A frame is painted with a layout made for its size. Android's surface takes its window's new
// size only once a frame is shown, so a frame behind the window is painted whether a step ran or
// not. After a single rotation that frame still has the old size, the one the last Update saw. But
// when the window changes again before the surface caught up (a window dragged in split screen),
// the painted frame has the size of the first change, which no Update saw if no step was due: the
// frame borrows one, as on the desktop. So does the first frame, when it comes before a step is
// due: it was painted before any Update. The loop is played at 120 frames a second, where every
// other frame runs no step, with a window that changes size on consecutive frames.
func TestAFramePaintedAfterAResizeIsLaidOutForItsSize(test *testing.T) {
	sizes := []size{{1080, 2400}, {2400, 1080}, {1200, 1080}, {1200, 2000}}
	for start := range 2 { // the first change on a frame that steps, and on one that does not
		app := &window.Application{Input: input.NewState()}
		var laidOut size
		app.Update = func(app *window.Application, _ float64) error {
			laidOut = size{app.Input.FramebufferWidth, app.Input.FramebufferHeight}
			return nil
		}
		clock := &fakeClock{now: time.Unix(0, 0), previous: time.Unix(0, 0)}
		surface, window := sizes[0], sizes[0]
		for frame := range 20 {
			clock.now = clock.now.Add(time.Second / 120)
			if change := frame - 4 - start; change >= 0 && change < len(sizes) {
				window = sizes[change]
			}
			before := size{app.Input.FramebufferWidth, app.Input.FramebufferHeight}
			app.Input.FramebufferWidth, app.Input.FramebufferHeight = surface.width, surface.height
			stepped, err := frameloop.StepFrame(clock, app, surface != before)
			if err != nil {
				test.Fatal(err)
			}
			if !paintWanted(app, frame == 0, surface != window, stepped) {
				continue
			}
			if laidOut != surface {
				test.Errorf("start %d, frame %d: painted at %v with a layout for %v", start, frame, surface, laidOut)
			}
			surface = window // the surface takes the window's size once a frame is shown
		}
	}
}
