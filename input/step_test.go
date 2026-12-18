package input

import "testing"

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

func TestAnyEventCountsAsInput(test *testing.T) {
	state := NewState()
	if state.Feed().HasInput() {
		test.Fatal("nothing happened yet")
	}
	state.Feed().SetKey(KeyA, true)
	if !state.Feed().HasInput() {
		test.Fatal("a key went down")
	}
	state.Feed().EndFrame()
	if state.Feed().HasInput() {
		test.Fatal("a key held from before is not new input")
	}
	state.Feed().MoveCursor(1, 1)
	state.Feed().MoveCursor(2, 1)
	if !state.Feed().HasInput() {
		test.Fatal("the pointer moved")
	}
	state.Feed().EndFrame()
	state.Feed().SetKey(KeyA, false)
	if !state.Feed().HasInput() {
		test.Fatal("a key went up: what showed it held must be drawn again")
	}
}

// A program that draws on demand asks HasInput whether a step needs a frame: a pad button going
// down or up is input as much as a key is.
func TestAPadButtonCountsAsInput(test *testing.T) {
	state := NewState()
	state.Feed().SetPadButton(PadA, true)
	if !state.Feed().HasInput() {
		test.Fatal("a pad button went down")
	}
	state.Feed().EndFrame()
	if state.Feed().HasInput() {
		test.Fatal("a pad button held from before is not new input")
	}
	state.Feed().SetPadButton(PadA, false)
	if !state.Feed().HasInput() {
		test.Fatal("a pad button went up")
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

func TestAnyHeldFollowsKeysAndButtons(test *testing.T) {
	state := NewState()
	if state.AnyHeld() {
		test.Fatal("nothing is held at first")
	}
	state.Feed().SetKey(KeyW, true)
	if !state.AnyHeld() {
		test.Error("a key held down counts")
	}
	state.Feed().SetKey(KeyW, false)
	state.Feed().SetButton(MouseLeft, true)
	if !state.AnyHeld() {
		test.Error("a button held down counts")
	}
	state.Feed().SetButton(MouseLeft, false)
	if state.AnyHeld() {
		test.Error("nothing is held once both are let go")
	}
}

// Holding a pad button or a stick sends no events, as holding a key does not: AnyHeld keeps a
// program that draws on demand drawing while one is held.
func TestAnyHeldFollowsThePad(test *testing.T) {
	state := NewState()
	state.Feed().SetPadButton(PadA, true)
	state.Feed().EndFrame()
	if !state.AnyHeld() {
		test.Error("a pad button held down counts")
	}
	state.Feed().SetPadButton(PadA, false)
	state.Feed().SetStick(0.5, 0)
	if !state.AnyHeld() {
		test.Error("a stick pushed away from the middle counts")
	}
	state.Feed().SetStick(0, 0)
	state.Feed().SetRightStick(0, -1)
	if !state.AnyHeld() {
		test.Error("the second stick counts too")
	}
	state.Feed().SetRightStick(0, 0)
	if state.AnyHeld() {
		test.Error("nothing is held once the pad is let go")
	}
}

// A window that loses the focus never hears the releases of what was held: ReleaseEverything lets
// go of keys (the last codes too), buttons and pad buttons, as their releases; nothing reads as
// pressed or held after, and the releases are the step's input.
func TestReleasingEverythingLetsGoOfKeysButtonsAndThePad(test *testing.T) {
	state := NewState()
	for _, key := range []Key{KeyW, KeySuper, KeyF12} {
		state.Feed().SetKey(key, true)
	}
	state.Feed().SetButton(MouseLeft, true)
	state.Feed().SetPadButton(PadA, true)
	state.Feed().EndFrame()
	state.Feed().ReleaseEverything()
	if state.AnyHeld() || state.Down(KeyW) || state.Down(KeySuper) || state.Down(KeyF12) || state.Button(MouseLeft) || state.PadDown(PadA) {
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

func TestFeedingTheStateAllocatesNothing(test *testing.T) {
	state := NewState()
	allocations := testing.AllocsPerRun(100, func() {
		state.Feed().SetKey(KeyA, true)
		state.Feed().MoveCursor(10, 20)
		state.Feed().SetStick(0.5, -0.5)
		state.Feed().EndFrame()
	})
	if allocations != 0 {
		test.Fatalf("feeding a frame allocated %v times", allocations)
	}
}

// A step's end and the questions a loop asks of it (was there input, is anything held), and
// letting go of everything when the window loses the focus, allocate nothing.
func TestEndingAStepAndReleasingEverythingAllocateNothing(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	allocations := allocationsAfterWarmUp(state, func() {
		feed.SetKey(KeyB, true)
		_ = feed.HasInput() && state.AnyHeld()
		feed.ReleaseEverything()
	})
	if allocations != 0 {
		test.Errorf("ending a step and releasing everything allocated %v times", allocations)
	}
}

// A trackpad swiped sideways, or a mouse's tilting wheel, scrolls only across: a program that
// sleeps until input arrives must wake for it as for a scroll down.
func TestAHorizontalScrollAloneCountsAsInput(test *testing.T) {
	state := NewState()
	state.Feed().AddHorizontalScroll(1)
	if !state.Feed().HasInput() {
		test.Fatal("a scroll across alone is not counted as input")
	}
}

// A drag that took the pointer outside the window, where the window is told of no leaving while a
// button is held, ends with the focus: the pointer is taken off the window, so nothing stays lit
// under where it was. A focus lost with the pointer inside, or with no drag, leaves it where it is.
func TestLosingTheFocusDuringADragOutsideTheWindowTakesThePointerOff(test *testing.T) {
	for _, each := range []struct {
		name     string
		x, y     float64
		dragging bool
		off      bool
	}{
		{"a drag outside", -40, 100, true, true},
		{"a drag past the right edge", 700, 100, true, true},
		{"a drag inside", 300, 100, true, false},
		{"no drag outside", -40, 100, false, false},
	} {
		state := NewState()
		state.WindowWidth, state.WindowHeight = 640, 480
		feed := state.Feed()
		feed.MoveCursor(300, 100)
		feed.SetButton(MouseLeft, each.dragging)
		feed.MoveCursor(each.x, each.y)
		feed.ReleaseEverything()
		feed.EndFrame()
		if off := state.CursorX != each.x; off != each.off {
			test.Errorf("%s: the pointer is at (%v, %v) after the focus went; taken off %v, want %v", each.name, state.CursorX, state.CursorY, off, each.off)
		}
	}
}
