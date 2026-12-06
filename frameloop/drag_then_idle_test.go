package frameloop

import (
	"testing"
	"time"
)

// Hunter q, round 85: what a person sees once a dragged window is let go.

// longestStillAfterDrag plays a second of a window dragged at 120 frames a second, then frames at
// its last size, and gives the longest run of frames after the drag that ran no step: frames a
// continuous program does not paint, and a program on demand does not answer in.
func longestStillAfterDrag(test *testing.T, onDemand bool) int {
	test.Helper()
	updates := 0
	app := countingApplication(&updates)
	app.DrawOnDemand = onDemand
	clock := NewClock(1.0 / 60)
	const frame = time.Second / 120
	clock.previous = time.Now()
	still, longest := 0, 0
	for index := range 240 {
		clock.previous = clock.previous.Add(-frame)
		dragging := index < 120
		stepped, err := StepFrame(clock, app, dragging)
		if err != nil {
			test.Fatal(err)
		}
		if dragging {
			continue
		}
		if stepped {
			still = 0
			continue
		}
		still++
		longest = max(longest, still)
	}
	return longest
}

// Once a drag ends, the program goes on at its pace: at 120 frames a second, at most every other
// frame runs no step, as before the drag. Paying back the quarter of a second borrowed during the
// drag runs no step for about 30 frames instead: the picture stands still, and a program on demand
// does not answer a click, for a quarter of a second after every drag.
func TestAProgramDoesNotStandStillAfterADrag(test *testing.T) {
	test.Skip("hunter: after a drag that borrowed up to mostSecondsCaughtUp, Advance runs no step until it is paid back: about 30 frames (a quarter of a second) at 120 Hz with no step, so a continuous program freezes and one on demand does not answer, after every drag (severity 2, regression e3486fd)")
	for _, onDemand := range []bool{false, true} {
		if longest := longestStillAfterDrag(test, onDemand); longest > 2 {
			test.Errorf("on demand %v: %d frames in a row ran no step after the drag", onDemand, longest)
		}
	}
}
