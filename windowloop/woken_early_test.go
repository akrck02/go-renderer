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
	test.Skip("hunter: a frame asked for later is forgotten when input or Wake comes first, without a pad (severity 2)")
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
