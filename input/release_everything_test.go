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
	state := NewState()
	state.Feed().SetTouch(1, 100, 100)
	state.Feed().EndFrame()
	state.Feed().ReleaseEverything()
	if fingers := len(state.Touches()); fingers != 0 {
		test.Fatalf("%d fingers still on the screen after the focus was lost", fingers)
	}
}

// A finger down when the focus goes is lifted for the pointer that follows fingers too (the
// browser's canvas keeps one): the next single touch after it is a press of its own, not the
// second finger of a gesture that lets the pointer go.
func TestATapAfterReleasingEverythingStillClicks(test *testing.T) {
	test.Skip("hunter: ReleaseEverything clears the state's touches but the TouchPointer (the browser canvas's fingers) still counts the lifted finger: the next tap is its second finger, which lets the pointer go, and since the count never falls back to 0 no tap clicks again until a pointercancel (severity 2)")
	state, pointer := NewState(), &TouchPointer{}
	pointer.Begin(state, 1, 100, 100, 1)
	state.Feed().EndFrame()
	state.Feed().ReleaseEverything() // the canvas lost the focus with the finger down
	state.Feed().EndFrame()
	pointer.Begin(state, 2, 50, 50, 1)
	if !state.ButtonPressed(MouseLeft) {
		test.Fatal("a single touch after the focus came back does not press")
	}
}
