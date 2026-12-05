package android

import (
	"testing"
	"time"
)

// A continuous program (DrawOnDemand off) whose frames all repeat the last picture is still held
// to the cap: the drawing thread wants a frame at every turn, and each frame runs one update step,
// so without the cap the program would update as fast as the processor allows. The turns follow
// the loop's own rule: sleep for wait, then begin a frame if the cap lets it.
func TestAFrameThatRepeatsTheLastStillCountsTowardTheCap(test *testing.T) {
	const framesPerSecond = 60
	const mostTurns = 10_000
	limit := frameCap{interval: time.Second / framesPerSecond}
	now := time.Unix(0, 0)
	end := now.Add(time.Second)
	steps := 0
	for turn := 0; turn < mostTurns && now.Before(end); turn++ {
		if limit.begin(now) {
			steps++ // the update runs; the picture is unchanged, so nothing is painted
		}
		now = now.Add(max(limit.wait(now), 0))
	}
	if steps > framesPerSecond+1 {
		test.Errorf("%d update steps in a second at a cap of %d frames a second", steps, framesPerSecond)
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
