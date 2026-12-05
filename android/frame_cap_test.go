package android

import (
	"testing"
	"time"

	"github.com/akrck02/go-renderer/frameloop"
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

// runFrames runs the drawing thread's frames for a while, as its loop does: a frame begins when
// the cap lets it, and runs its update steps. It returns the updates, the frames and the time.
func runFrames(test *testing.T, framesPerSecond int, onDemand bool, length time.Duration) (updates, frames int, elapsed time.Duration) {
	test.Helper()
	app := &window.Application{Options: window.Options{DrawOnDemand: onDemand}}
	app.Update = func(*window.Application, float64) error { updates++; return nil }
	clock := frameloop.NewClock(0)
	limit := frameCap{interval: time.Second / time.Duration(framesPerSecond)}
	start := time.Now()
	for time.Since(start) < length {
		if !limit.begin(time.Now()) {
			time.Sleep(limit.wait(time.Now()))
			continue
		}
		frames++
		if _, err := stepFrame(clock, app); err != nil {
			test.Fatal(err)
		}
	}
	return updates, frames, time.Since(start)
}

// A program that draws continuously runs as many update steps as the time requires, whatever the
// cap: at 30, 60 or 120 frames a second, half a second is about 30 steps of 1/60 of a second, as
// on the desktop and in the browser. One step a frame ran 120 frames' worth at a cap of 120.
func TestAContinuousProgramsPaceFollowsTheClockAtEveryCap(test *testing.T) {
	const stepSeconds = 1.0 / 60
	for _, framesPerSecond := range []int{30, 60, 120} {
		updates, _, elapsed := runFrames(test, framesPerSecond, false, 500*time.Millisecond)
		due := int(elapsed.Seconds() / stepSeconds)
		if updates < due-2 || updates > due+1 {
			test.Errorf("at a cap of %d: %d update steps in %v, want about %d", framesPerSecond, updates, elapsed, due)
		}
	}
}

// A program that draws on demand runs one update step a frame, on Android as everywhere.
func TestAProgramThatDrawsOnDemandStepsOnceAFrame(test *testing.T) {
	updates, frames, _ := runFrames(test, 120, true, 100*time.Millisecond)
	if updates != frames {
		test.Errorf("%d update steps in %d frames, want one a frame", updates, frames)
	}
}
