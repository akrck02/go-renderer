package window

import (
	"testing"
	"time"

	"github.com/akrck02/go-renderer/input"
)

// takeAsked takes each request of state, giving the delay asked, as opengl's capture does.
// stillInput is an input state whose clock stands still: a request's time left is what it asked.
func stillInput() *input.State {
	state := input.NewState()
	stopped := time.Unix(1000, 0)
	state.Now = func() time.Time { return stopped }
	return state
}

// askingInTurn is a program's frame that asks for the next frame with each of delays in turn,
// then for none, counting the frames drawn; the first delay is asked before the capture settles.
func askingInTurn(state *input.State, delays []time.Duration, drawn *int) func() error {
	if len(delays) > 0 {
		state.RequestFrame(delays[0])
		delays = delays[1:]
	}
	return func() error {
		*drawn++
		if len(delays) > 0 {
			state.RequestFrame(delays[0])
			delays = delays[1:]
		}
		return nil
	}
}

func TestACaptureWaitsWhileTheProgramMovesButNotForALaterFrame(test *testing.T) {
	cases := []struct {
		name     string
		requests []time.Duration // the delays asked for, one per frame; then none
		drawn    int
	}{
		{"nothing moves", nil, 0},
		{"a motion of three frames", []time.Duration{16 * time.Millisecond, 16 * time.Millisecond, 16 * time.Millisecond}, 3},
		{"a caret's blink is not motion", []time.Duration{500 * time.Millisecond}, 0},
		{"a frame asked exactly shortestWait ahead is a wait", []time.Duration{shortestWait}, 0},
	}
	for _, each := range cases {
		state, drawn := stillInput(), 0
		err := settle(state.Feed(), askingInTurn(state, each.requests, &drawn), func(time.Duration) {})
		if err != nil || drawn != each.drawn {
			test.Errorf("%s: drew %d frames (err %v), not %d", each.name, drawn, err, each.drawn)
		}
	}
}

func TestACaptureStopsWaitingForAMotionThatNeverEnds(test *testing.T) {
	state, drawn := stillInput(), 0
	state.RequestFrame(16 * time.Millisecond)
	forever := func() error { drawn++; state.RequestFrame(16 * time.Millisecond); return nil }
	if err := settle(state.Feed(), forever, func(time.Duration) {}); err != nil {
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
	state := stillInput()
	state.RequestFrame(0)
	atOnce := func() error { time.Sleep(drawing); state.RequestFrame(0); return nil }
	started := time.Now()
	if err := settle(state.Feed(), atOnce, func(time.Duration) {}); err != nil {
		test.Fatal(err)
	}
	if took := time.Since(started); took > settleLimit+time.Second {
		test.Errorf("settling took %v, past the limit of %v", took, settleLimit)
	}
}

// A capture waits for motion, not for a wait: a frame asked for just over shortestWait ahead (a
// caret's blink at 101 ms) is not waited for, however long the frame that asked took to draw.
// Judged by the time left of the request (Feed.TakeFrameRequest), which a draw of 2 ms brings
// under shortestWait, Settle drew again until its limit, as Metal's capture did; it judges the
// delay asked (Feed.AskedFrameDelay), as the loops' own frames do.
func TestACaptureDoesNotWaitForAFrameAskedJustOverAMotionsAhead(test *testing.T) {
	const asked = shortestWait + time.Millisecond
	state := input.NewState()
	now := time.Unix(1000, 0)
	state.Now = func() time.Time {
		now = now.Add(time.Millisecond) // read twice a frame: a frame takes 2 ms
		return now
	}
	drawn := 0
	drawFrame := func() error {
		drawn++
		state.RequestFrame(asked) // the caret asks for its next blink
		return nil
	}
	state.RequestFrame(asked) // in the last frame before the capture settles,
	state.Now()               // which goes on drawing after it asked
	if err := settle(state.Feed(), drawFrame, func(time.Duration) {}); err != nil {
		test.Fatal(err)
	}
	if drawn != 0 {
		test.Errorf("a capture drew %d frames for a frame asked %v ahead; want none", drawn, asked)
	}
}

// Frames asked for at once, drawn quickly, count as a millisecond each: a capture draws at most
// settleLimit's worth of them (2,000), not as many as fit in two seconds of real time.
func TestFramesAskedForAtOnceCountAMillisecondEach(test *testing.T) {
	state := stillInput()
	state.RequestFrame(0)
	drawn := 0
	atOnce := func() error { drawn++; state.RequestFrame(0); return nil }
	if err := settle(state.Feed(), atOnce, func(time.Duration) {}); err != nil {
		test.Fatal(err)
	}
	if most := int(settleLimit / time.Millisecond); drawn > most {
		test.Errorf("%d frames asked at once were drawn, want at most %d", drawn, most)
	}
}

// Every desktop backend draws its capture the same way: a few frames for the buffers and the
// camera to settle, then more while the program moves; an application without input asks for no
// frames, so it draws the first few only.
func TestACaptureDrawsItsSettlingFramesThenWaitsForRest(test *testing.T) {
	state := stillInput()
	drawn := 0
	moving := &Application{Input: state}
	if err := SettleForCapture(moving, askingInTurn(state, []time.Duration{0, 0, 0, 10 * time.Millisecond}, &drawn)); err != nil {
		test.Fatal(err)
	}
	if want := settlingFrames + 1; drawn != want {
		test.Errorf("a program moving one frame past the settling ones drew %d frames, want %d", drawn, want)
	}
	drawn = 0
	if err := SettleForCapture(&Application{}, func() error { drawn++; return nil }); err != nil {
		test.Fatal(err)
	}
	if drawn != settlingFrames {
		test.Errorf("a program without input drew %d frames, want %d", drawn, settlingFrames)
	}
}
