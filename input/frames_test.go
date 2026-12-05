package input

import "testing"

// These lock in what a program reads from one State step after step, before the State's insides
// change: what lasts one step, and what lasts until the backend says otherwise.

func TestAKeyTappedWithinOneStepIsPressedThatStepOnly(test *testing.T) {
	state := NewState()
	state.Feed().SetKey(KeySpace, true)
	state.Feed().SetKey(KeySpace, false)
	if !state.Pressed(KeySpace) || state.Down(KeySpace) {
		test.Fatalf("pressed %v, down %v; want pressed and already up", state.Pressed(KeySpace), state.Down(KeySpace))
	}
	state.Feed().EndFrame()
	if state.Pressed(KeySpace) {
		test.Fatal("the tap is still pressed in the next step")
	}
}

func TestAHeldKeyStaysDownAcrossStepsButIsPressedOnce(test *testing.T) {
	state := NewState()
	state.Feed().SetKey(KeyW, true)
	state.Feed().EndFrame()
	state.Feed().SetKey(KeyW, true) // a backend may say again that it is down
	if !state.Down(KeyW) || state.Pressed(KeyW) {
		test.Fatalf("down %v, pressed %v in the second step; want down, not pressed again", state.Down(KeyW), state.Pressed(KeyW))
	}
}

func TestScrollMovementTextAndClaimsLastOneStep(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.MoveCursor(10, 10)
	feed.EndFrame()
	feed.MoveCursor(30, 25)
	feed.AddScroll(2)
	feed.AddScroll(1)
	feed.AddHorizontalScroll(-1)
	feed.AddCharacter('a')
	state.ClaimMouse()
	state.ClaimKeyboard()
	if state.ScrollDelta != 3 || state.ScrollDeltaX != -1 || state.CursorDeltaX != 20 || state.CursorDeltaY != 15 || state.TypedText() != "a" {
		test.Fatalf("scroll %v,%v, movement %v,%v, text %q in the step they happened",
			state.ScrollDelta, state.ScrollDeltaX, state.CursorDeltaX, state.CursorDeltaY, state.TypedText())
	}
	feed.EndFrame()
	if state.ScrollDelta != 0 || state.ScrollDeltaX != 0 || state.CursorDeltaX != 0 || state.TypedText() != "" ||
		state.MouseClaimed() || state.KeyboardClaimed() {
		test.Fatal("a step's scroll, movement, text or claims reached the next step")
	}
	if state.CursorX != 30 || state.CursorY != 25 {
		test.Fatalf("the cursor moved to %v,%v at the end of the step", state.CursorX, state.CursorY)
	}
}

func TestSticksAndHeldButtonsStayUntilTheBackendChangesThem(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.SetStick(0.5, -1)
	feed.SetButton(MouseLeft, true)
	feed.SetPadButton(PadA, true)
	feed.EndFrame()
	feed.EndFrame()
	if x, y := state.Stick(); x != 0.5 || y != -1 {
		test.Fatalf("the stick reads %v,%v two steps later", x, y)
	}
	if !state.Button(MouseLeft) || state.ButtonPressed(MouseLeft) || !state.PadDown(PadA) || state.PadPressed(PadA) {
		test.Fatal("held buttons were let go, or pressed again, by the steps' ends")
	}
}

func TestARequestForTheWholeScreenOrALockedCursorOutlivesTheStep(test *testing.T) {
	state := NewState()
	state.SetFullscreen(true)
	state.LockCursor(true)
	state.Feed().EndFrame()
	if !state.Fullscreen() || !state.CursorLocked() {
		test.Fatal("the end of a step undid what the program asked for")
	}
}
