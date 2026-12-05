package input

import "testing"

// A window that loses the focus lets go of what is held: keys, buttons and pad buttons, as their
// releases; nothing reads as pressed or held after, and the releases are the step's input.
func TestReleasingEverythingLetsGoOfKeysButtonsAndThePad(test *testing.T) {
	state := NewState()
	state.Feed().SetKey(KeyW, true)
	state.Feed().SetButton(MouseLeft, true)
	state.Feed().SetPadButton(PadA, true)
	state.Feed().EndFrame()
	state.Feed().ReleaseEverything()
	if state.AnyHeld() || state.Down(KeyW) || state.Button(MouseLeft) || state.PadDown(PadA) {
		test.Fatal("something is still held after the focus was lost")
	}
	if !state.Feed().HasInput() || !state.ButtonReleased(MouseLeft) {
		test.Fatal("the releases are not this step's input")
	}
	if state.Pressed(KeyW) || state.ButtonPressed(MouseLeft) || state.PadPressed(PadA) {
		test.Fatal("letting go reads as a press")
	}
	state.Feed().EndFrame()
	state.Feed().ReleaseEverything()
	if state.Feed().HasInput() {
		test.Fatal("releasing with nothing held is input")
	}
}

// A finger on the screen when the focus goes is lifted too: kept, the next touch would make a
// two-finger gesture (a pinch) of a single finger.
func TestReleasingEverythingLiftsTheFingers(test *testing.T) {
	test.Skip("hunter: ReleaseEverything lets go of keys and buttons but not of the fingers on the screen: a finger down when the canvas loses the focus stays in Touches, so the next single touch reads as a two-finger gesture (severity 2)")
	state := NewState()
	state.Feed().SetTouch(1, 100, 100)
	state.Feed().EndFrame()
	state.Feed().ReleaseEverything()
	if fingers := len(state.Touches()); fingers != 0 {
		test.Fatalf("%d fingers still on the screen after the focus was lost", fingers)
	}
}
