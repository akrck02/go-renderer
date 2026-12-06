package frameloop

import (
	"testing"
	"time"
)

func TestACaptureWaitsWhileTheProgramMovesButNotForALaterFrame(test *testing.T) {
	cases := []struct {
		name     string
		requests []time.Duration // the delays asked for, one per frame; then none
		drawn    int
	}{
		{"nothing moves", nil, 0},
		{"a motion of three frames", []time.Duration{16 * time.Millisecond, 16 * time.Millisecond, 16 * time.Millisecond}, 3},
		{"a caret's blink is not motion", []time.Duration{500 * time.Millisecond}, 0},
	}
	for _, each := range cases {
		requests, drawn := each.requests, 0
		next := func() (time.Duration, bool) {
			if len(requests) == 0 {
				return 0, false
			}
			delay := requests[0]
			requests = requests[1:]
			return delay, true
		}
		err := Settle(next, func() error { drawn++; return nil }, func(time.Duration) {})
		if err != nil || drawn != each.drawn {
			test.Errorf("%s: drew %d frames (err %v), not %d", each.name, drawn, err, each.drawn)
		}
	}
}

func TestACaptureStopsWaitingForAMotionThatNeverEnds(test *testing.T) {
	drawn := 0
	forever := func() (time.Duration, bool) { return 16 * time.Millisecond, true }
	if err := Settle(forever, func() error { drawn++; return nil }, func(time.Duration) {}); err != nil {
		test.Fatal(err)
	}
	if limit := int(settleLimit / (16 * time.Millisecond)); drawn != limit {
		test.Errorf("drew %d frames, not the %d that fit in the limit", drawn, limit)
	}
}

// Frames asked for at once, each taking real time to draw, stop at the limit in real time: counted
// as a millisecond each, 2,000 of them took over a minute of a capture.
func TestFramesAskedForAtOnceStopAtTheLimitInRealTime(test *testing.T) {
	const drawing = 5 * time.Millisecond
	atOnce := func() (time.Duration, bool) { return 0, true }
	started := time.Now()
	if err := Settle(atOnce, func() error { time.Sleep(drawing); return nil }, func(time.Duration) {}); err != nil {
		test.Fatal(err)
	}
	if took := time.Since(started); took > settleLimit+time.Second {
		test.Errorf("settling took %v, past the limit of %v", took, settleLimit)
	}
}
