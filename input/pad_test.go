package input

import (
	"math"
	"testing"
)

func TestAPadButtonIsPressedOnceAndHeldUntilLetGo(test *testing.T) {
	state := NewState()
	state.Feed().SetPadButton(PadA, true)
	if !state.PadPressed(PadA) || !state.PadDown(PadA) {
		test.Fatal("a pad button going down is not pressed and held")
	}
	state.Feed().EndFrame()
	state.Feed().SetPadButton(PadA, true)
	if state.PadPressed(PadA) || !state.PadDown(PadA) {
		test.Fatal("a pad button held is pressed again")
	}
	state.Feed().SetPadButton(PadA, false)
	if state.PadDown(PadA) {
		test.Fatal("a pad button let go is still held")
	}
}

// A button number past the pad's buttons, or below them, is ignored, not a crash.
func TestAnUnknownPadButtonIsIgnored(test *testing.T) {
	state := NewState()
	state.Feed().SetPadButton(padButtonCount, true)
	state.Feed().SetPadButton(-1, true)
	if state.Feed().HasInput() || state.AnyHeld() {
		test.Error("an unknown pad button is seen")
	}
}

// A press shorter than a frame is still a press: the button went down and up between two steps.
func TestAPadButtonDownAndUpInOneFrameIsPressedButNotHeld(test *testing.T) {
	state := NewState()
	state.Feed().SetPadButton(PadA, true)
	state.Feed().SetPadButton(PadA, false)
	if !state.PadPressed(PadA) || state.PadDown(PadA) {
		test.Fatalf("pressed %v, down %v: want pressed and not down", state.PadPressed(PadA), state.PadDown(PadA))
	}
	if !state.Feed().HasInput() || state.AnyHeld() {
		test.Fatal("a tap is input, and leaves nothing held")
	}
	state.Feed().EndFrame()
	if state.PadPressed(PadA) || state.Feed().HasInput() {
		test.Fatal("the tap outlived its frame")
	}
}

// A stick that reads NaN or infinity (a driver's glitch) is at rest: stored as it came, AnyHeld
// would keep a program on demand awake for ever and a camera would move to nowhere. One past ±1
// is kept at ±1, as the stick promises.
func TestAStickReadingNoNumberIsAtRestAndOnePastTheEdgeIsAtTheEdge(test *testing.T) {
	cases := []struct{ reading, want float64 }{
		{math.NaN(), 0}, {math.Inf(1), 0}, {math.Inf(-1), 0}, {3, 1}, {-3, -1}, {0.5, 0.5},
	}
	for _, sample := range cases {
		state := NewState()
		state.Feed().SetStick(sample.reading, sample.reading)
		state.Feed().SetRightStick(sample.reading, sample.reading)
		x, y := state.Stick()
		rightX, rightY := state.RightStick()
		if x != sample.want || y != sample.want || rightX != sample.want || rightY != sample.want {
			test.Errorf("a stick reading %v gives %v, %v and %v, %v, want %v", sample.reading, x, y, rightX, rightY, sample.want)
		}
		if held := state.AnyHeld(); held != (sample.want != 0) {
			test.Errorf("a stick reading %v counts as held: %t", sample.reading, held)
		}
	}
}

// BenchmarkReadingAPadForAFrame measures a frame of a game reading a pad: every button set by the
// backend, then asked whether it is held and whether it was just pressed.
func BenchmarkReadingAPadForAFrame(benchmark *testing.B) {
	state := NewState()
	answered := 0
	benchmark.ReportAllocs()
	for range benchmark.N {
		for button := range padButtonCount {
			state.Feed().SetPadButton(button, button%2 == 0)
		}
		for button := range padButtonCount {
			if state.PadDown(button) && state.PadPressed(button) {
				answered++
			}
		}
		state.Feed().EndFrame()
	}
	if answered == 0 {
		benchmark.Fatal("no button was read as pressed")
	}
}

// A pad is read every frame of a game, its sticks included: feeding and reading it allocates
// nothing, so a regression fails here and not only in the benchmark above.
func TestFeedingAndReadingAPadAllocatesNothing(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	allocations := allocationsAfterWarmUp(state, func() {
		feed.SetPadLayout(XboxLayout)
		feed.SetPadButton(PadA, true)
		feed.SetStick(0.3, 0.2)
		feed.SetRightStick(-1, 1)
		_ = state.PadDown(PadA) && state.PadPressed(PadA)
		_, _ = state.Stick()
		_, _ = state.RightStick()
		_ = state.PadLayout()
		feed.SetPadButton(PadA, false)
	})
	if allocations != 0 {
		test.Errorf("feeding and reading a pad allocated %v times a step", allocations)
	}
}
