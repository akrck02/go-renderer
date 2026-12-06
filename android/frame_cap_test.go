package android

import (
	"testing"
	"time"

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

func (clock *fakeClock) StepOnce(app *window.Application) error {
	clock.previous, clock.accumulated = clock.now, 0
	clock.steps++
	return app.Update(app, fakeStep.Seconds())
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
		if _, err := stepFrame(clock, app); err != nil {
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

// A program that draws on demand runs one update step a frame, on Android as everywhere.
func TestAProgramThatDrawsOnDemandStepsOnceAFrame(test *testing.T) {
	updates, frames := runFrames(test, 120, true, 100*time.Millisecond)
	if updates != frames {
		test.Errorf("%d update steps in %d frames, want one a frame", updates, frames)
	}
}
