package framepacing

import (
	"testing"
	"time"
)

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
