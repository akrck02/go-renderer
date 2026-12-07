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

// A program asks for its next frame with a delay (an animation's next step, a cursor's blink),
// and may ask more than once before it comes: the earliest wins, or a blink asked for after a
// longer animation step would come late.
func TestOfTwoFramesAskedForWithADelayTheEarlierStands(test *testing.T) {
	start := time.Unix(1000, 0)
	var schedule FrameSchedule
	schedule.RequestAt(start.Add(500 * time.Millisecond))
	schedule.RequestAt(start.Add(100 * time.Millisecond))
	schedule.RequestAt(start.Add(300 * time.Millisecond))
	if want := start.Add(100 * time.Millisecond); !schedule.at.Equal(want) {
		test.Fatalf("the frame is due at %v, want %v", schedule.at.Sub(start), want.Sub(start))
	}
}

// A frame asked for with a delay is drawn once its time comes, and only then.
func TestAFrameAskedForWithADelayIsDueWhenItsTimeComes(test *testing.T) {
	start := time.Unix(1000, 0)
	var schedule FrameSchedule
	schedule.RequestAt(start.Add(100 * time.Millisecond))
	schedule.Arrive(start.Add(99 * time.Millisecond))
	if schedule.Asked {
		test.Fatal("the frame is due before its time")
	}
	schedule.Arrive(start.Add(100 * time.Millisecond))
	if !schedule.Asked || !schedule.at.IsZero() {
		test.Fatalf("at its time the frame is asked %v, still waiting for %v", schedule.Asked, schedule.at)
	}
}

// The drawing thread sleeps until the cap lets an asked frame begin, until a frame asked for with
// a delay is due, or, with nothing due, until something happens: a program drawing on demand costs
// no battery while nothing changes.
func TestTheDrawingThreadSleepsUntilTheNextFrameIsDue(test *testing.T) {
	start := time.Unix(1000, 0)
	limit := FrameCap{Interval: 16 * time.Millisecond, lastFrame: start}
	asked := FrameSchedule{Asked: true}
	if wait, due := asked.Wait(start.Add(6*time.Millisecond), &limit); !due || wait != 10*time.Millisecond {
		test.Errorf("an asked frame: waits %v (due %v), want 10ms", wait, due)
	}
	later := FrameSchedule{at: start.Add(time.Second)}
	if wait, due := later.Wait(start, &limit); !due || wait != time.Second {
		test.Errorf("a frame asked for in a second: waits %v (due %v), want 1s", wait, due)
	}
	var idle FrameSchedule
	if _, due := idle.Wait(start, &limit); due {
		test.Error("with nothing asked for, a frame is due")
	}
}

// The drawing thread asks the cap and the schedule at every turn of its loop: they allocate
// nothing.
func TestPacingAFrameAllocatesNothing(test *testing.T) {
	limit := &FrameCap{Interval: time.Second / 60}
	schedule := &FrameSchedule{}
	now := time.Unix(1000, 0)
	allocations := testing.AllocsPerRun(100, func() {
		now = now.Add(time.Millisecond)
		schedule.RequestAt(now.Add(time.Millisecond))
		schedule.Arrive(now)
		schedule.Wait(now, limit)
		limit.Begin(now)
	})
	if allocations != 0 {
		test.Errorf("pacing a frame allocated %v times", allocations)
	}
}
