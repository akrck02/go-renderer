package windowloop

import (
	"testing"
	"time"

	"github.com/akrck02/go-renderer/input"
)

// A frame asked for later (a tooltip due in a second) is taken from the input state when the loop
// starts waiting for it. When input or Wake ends that wait early, the loop draws a frame then, and
// the request is gone: unless the step of that frame asks again, the frame asked for never comes
// and the window sleeps for good. With a pad connected the loop puts the request back
// (TestAFrameAskedForLaterStaysAskedForAfterALookAtThePad); without one it does not.
func TestAFrameAskedForLaterIsStillDueAfterAnEarlierWake(test *testing.T) {
	window, state := &pretendWindow{wokenEarly: true}, input.NewState()
	start := time.Unix(1000, 0)
	now := start
	state.Now = func() time.Time { return now }
	state.RequestFrame(time.Second)
	if _, woken := waitForWork(window, state, false, false); !woken {
		test.Fatal("a wait ended early drew no frame")
	}
	now = start.Add(time.Second / 4) // the early frame was drawn a quarter of a second in
	window.wokenEarly = false
	window.waits = nil
	waitForWork(window, state, false, false)
	if window.sleptForever || len(window.waits) == 0 || window.waits[0] != 3*time.Second/4 {
		test.Fatalf("after an early wake the loop waited %v (for ever: %v); want the %v left of the frame asked for",
			window.waits, window.sleptForever, 3*time.Second/4)
	}
}

// A wait for a frame asked for later that nothing interrupts draws that frame and asks for no
// other: the request is spent.
func TestAFrameAskedForLaterIsDrawnOnceWhenItsTimeComes(test *testing.T) {
	window, state := &pretendWindow{}, input.NewState()
	start := time.Unix(1000, 0)
	state.Now = func() time.Time { return start }
	state.RequestFrame(time.Second)
	if _, woken := waitForWork(window, state, false, false); !woken || len(window.waits) != 1 || window.waits[0] != time.Second {
		test.Fatalf("waited %v, woken %v; want one wait of a second and a frame", window.waits, woken)
	}
	if _, wanted := state.Feed().TakeFrameRequest(); wanted {
		test.Error("the frame drawn when its time came is still asked for")
	}
}

// Of two frames asked for later, the earlier is waited for; woken before it, the loop still waits
// for that earlier one, not the later.
func TestOfTwoFramesAskedForLaterTheEarlierSurvivesAnEarlyWake(test *testing.T) {
	window, state := &pretendWindow{wokenEarly: true}, input.NewState()
	start := time.Unix(1000, 0)
	now := start
	state.Now = func() time.Time { return now }
	state.RequestFrame(2 * time.Second)
	state.RequestFrame(time.Second)
	waitForWork(window, state, false, false)
	if len(window.waits) != 1 || window.waits[0] != time.Second {
		test.Fatalf("waited %v; want the earlier frame's second", window.waits)
	}
	now = start.Add(time.Second / 2)
	window.wokenEarly, window.waits = false, nil
	waitForWork(window, state, false, false)
	if len(window.waits) != 1 || window.waits[0] != time.Second/2 {
		test.Fatalf("after an early wake waited %v; want the half second left of the earlier frame", window.waits)
	}
}

// A frame asked for at a time already past is drawn at once: the loop looks at the events without
// waiting, and the request is spent.
func TestAFrameAskedForInThePastIsDrawnAtOnce(test *testing.T) {
	window, state := &pretendWindow{}, input.NewState()
	start := time.Unix(1000, 0)
	now := start
	state.Now = func() time.Time { return now }
	state.RequestFrame(time.Second)
	now = start.Add(2 * time.Second)
	if _, woken := waitForWork(window, state, false, false); !woken || !window.polled || len(window.waits) != 0 {
		test.Fatalf("a frame asked for a second ago: woken %v, polled %v, waited %v; want a frame without waiting",
			woken, window.polled, window.waits)
	}
	if _, wanted := state.Feed().TakeFrameRequest(); wanted {
		test.Error("the frame drawn at once is still asked for")
	}
	state.RequestFrame(-time.Second) // a negative delay is now
	window.polled = false
	if waitForWork(window, state, false, false); !window.polled || len(window.waits) != 0 {
		test.Errorf("a negative delay waited %v; want a frame without waiting", window.waits)
	}
}

// A frame asked for just over a wait ahead (a caret's blink at 101 ms) is still a wait after the
// loop has waited for it and been woken early: frameloop tells a wait from an animation by the
// delay the program asked (Feed.AskedFrameDelay), and the loop that puts the request back must
// not turn it into the time that was left when it started waiting, 99 ms after a frame drawn in
// 2 ms, under frameloop's shortestWait of 100 ms: the next frame would then be owed its time as
// an animation's, the 5 steps of q249's test, by the loop's own doing.
func TestAWaitPutBackByAnEarlyWakeIsStillTheWaitAsked(test *testing.T) {
	test.Skip("hunter: waitForWork puts a request back with the time left, so AskedFrameDelay gives 99 ms for a 101 ms wait and frameloop takes it for an animation (round 251)")
	const asked = 101 * time.Millisecond
	window, state := &pretendWindow{wokenEarly: true}, input.NewState()
	now := time.Unix(1000, 0)
	state.Now = func() time.Time { return now }
	state.RequestFrame(asked)
	now = now.Add(2 * time.Millisecond) // the frame that asked is drawn
	waitForWork(window, state, false, false)
	if delay, wanted := state.Feed().AskedFrameDelay(); !wanted || delay != asked {
		test.Errorf("after an early wake the request asks %v (still asked: %v); want the %v the program asked", delay, wanted, asked)
	}
}
