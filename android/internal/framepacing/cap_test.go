package framepacing

import (
	"testing"
	"time"
)

// A continuous program (DrawOnDemand off) whose frames all repeat the last picture is still held
// to the cap: the drawing thread wants a frame at every turn, so without the cap it would run
// frames, each with its work, as fast as the processor allows. The turns follow
// the loop's own rule: sleep for wait, then begin a frame if the cap lets it.
func TestAFrameThatRepeatsTheLastStillCountsTowardTheCap(test *testing.T) {
	const framesPerSecond = 60
	const mostTurns = 10_000
	limit := FrameCap{Interval: time.Second / framesPerSecond}
	now := time.Unix(0, 0)
	end := now.Add(time.Second)
	frames := 0
	for turn := 0; turn < mostTurns && now.Before(end); turn++ {
		if limit.Begin(now) {
			frames++ // the frame runs; the picture is unchanged, so nothing is painted
		}
		now = now.Add(max(limit.Wait(now), 0))
	}
	if frames > framesPerSecond+1 {
		test.Errorf("%d frames in a second at a cap of %d frames a second", frames, framesPerSecond)
	}
}

// A frame may begin once a whole interval has passed since the last one began, not before.
func TestAFrameBeginsOnlyAnIntervalAfterTheLast(test *testing.T) {
	limit := FrameCap{Interval: 10 * time.Millisecond}
	start := time.Unix(100, 0)
	if !limit.Begin(start) {
		test.Fatal("the first frame may not begin")
	}
	if limit.Begin(start.Add(9 * time.Millisecond)) {
		test.Error("a frame began 9 ms after the last, at a 10 ms interval")
	}
	if !limit.Begin(start.Add(10 * time.Millisecond)) {
		test.Error("a frame could not begin a whole interval after the last")
	}
}
