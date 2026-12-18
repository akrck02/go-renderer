package input

import "testing"

func TestUnclaimedHidesWhatTheInterfaceUses(test *testing.T) {
	state := NewState()
	state.Feed().SetButton(MouseLeft, true)
	state.Feed().MoveCursor(0, 0)
	state.Feed().MoveCursor(10, 0)
	state.Feed().AddScroll(1)
	state.Feed().SetKey(KeyW, true)
	state.Feed().AddCharacter('w')

	free := state.Unclaimed()
	if !free.Button(MouseLeft) || free.CursorDeltaX != 10 || !free.Down(KeyW) || free.TypedText() != "w" {
		test.Fatal("nothing claimed: the copy is the same")
	}

	state.ClaimMouse()
	free = state.Unclaimed()
	if free.Button(MouseLeft) || free.CursorDeltaX != 0 || free.ScrollDelta != 0 || !free.Down(KeyW) {
		test.Fatal("a claimed mouse is hidden, the keyboard is not")
	}
	if free.CursorX != 10 {
		test.Fatal("the pointer position is still known")
	}

	state.ClaimKeyboard()
	free = state.Unclaimed()
	if free.Down(KeyW) || free.TypedText() != "" {
		test.Fatal("a claimed keyboard is hidden")
	}

	state.Feed().EndFrame()
	if state.MouseClaimed() || state.KeyboardClaimed() {
		test.Fatal("claims last one step")
	}
}

func TestAClaimedKeyboardHidesAKeyPressedTwice(test *testing.T) {
	state, clock := newStateWithClock()
	tap(state, clock, KeyShift)
	state.Feed().SetKey(KeyShift, true)
	state.ClaimKeyboard() // a text field has the keyboard
	free := state.Unclaimed()
	if free.Pressed(KeyShift) {
		test.Fatal("the claimed press reaches the copy")
	}
	if free.PressedTwice(KeyShift) {
		test.Fatal("the claimed double press reaches the copy")
	}
}

// Unclaimed gives the parts of a program that read input after an interface (the viewer's cameras
// and shortcuts) a copy of the state, and the copy carries the program's side too: TakeBack,
// RequestFrame and the window's Requests. What such a part asks through the copy never reaches
// the state the backend reads. A back answered there counts as unanswered, and on a phone the
// program leaves (BackUnanswered); a frame asked for there never comes; a full screen asked for
// there never opens. Reading what happened is one job, asking the window another: what a program
// asks through any State it is given reaches its window.
func TestWhatAProgramAsksThroughTheUnclaimedCopyReachesTheWindow(test *testing.T) {
	for _, each := range []struct {
		name    string
		ask     func(copied *State)
		reached func(state *State) bool
	}{
		{"a back taken", func(copied *State) { copied.TakeBack() }, func(state *State) bool {
			state.Feed().EndFrame()
			return !state.Feed().BackUnanswered()
		}},
		{"a frame asked for", func(copied *State) { copied.RequestFrame(0) }, func(state *State) bool {
			_, requested := state.Feed().TakeFrameRequest()
			return requested
		}},
		{"the whole screen asked for", func(copied *State) { copied.SetFullscreen(true) }, func(state *State) bool {
			return state.Fullscreen()
		}},
	} {
		state := NewState()
		state.Feed().PressBack()
		copied := state.Unclaimed()
		each.ask(&copied)
		if !each.reached(state) {
			test.Errorf("%s through the unclaimed copy did not reach the window", each.name)
		}
	}
}

// A program asks through the unclaimed copy every frame (a camera asks for the next frame, a
// screen takes the back): the parts they share are made once, so a frame allocates nothing.
func TestAskingThroughTheUnclaimedCopyAllocatesNothing(test *testing.T) {
	state := NewState()
	allocations := testing.AllocsPerRun(100, func() {
		state.Feed().PressBack()
		copied := state.Unclaimed()
		copied.RequestFrame(0)
		copied.TakeBack()
		copied.SetCursorShape(CursorHand)
		state.Feed().TakeFrameRequest()
		state.Feed().EndFrame()
	})
	if allocations != 0 {
		test.Fatalf("asking through the copy allocated %v times a frame", allocations)
	}
}
