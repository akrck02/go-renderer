package input

import "testing"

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

// A key going up is input (what was drawn for it held may change), but not a press.
func TestAKeyGoingUpIsInputButNotAPress(test *testing.T) {
	state := NewState()
	state.Feed().SetKey(KeyW, true)
	state.Feed().EndFrame()
	state.Feed().SetKey(KeyW, false)
	if !state.Feed().HasInput() {
		test.Fatal("a key going up is not input")
	}
	if state.Pressed(KeyW) || state.Down(KeyW) || state.AnyHeld() {
		test.Fatal("a key going up reads as pressed or held")
	}
}

// A key let go that was never seen going down (held before the window had focus) is no input.
func TestAKeyUpNeverSeenDownIsNoInput(test *testing.T) {
	state := NewState()
	state.Feed().SetKey(KeyW, false)
	state.Feed().SetPadButton(PadB, false)
	if state.Feed().HasInput() {
		test.Fatal("letting go of what was not held counts as input")
	}
}
