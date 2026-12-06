package input

import (
	"testing"
	"time"
)

// fakeClock is a clock tests move by hand.
type fakeClock struct{ now time.Time }

func (clock *fakeClock) read() time.Time { return clock.now }

func newStateWithClock() (*State, *fakeClock) {
	clock := &fakeClock{now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	state := NewState()
	state.Now = clock.read
	return state, clock
}

func click(state *State, button MouseButton) {
	state.Feed().SetButton(button, true)
	state.Feed().SetButton(button, false)
}

func TestButtonEdgesLastOneStep(test *testing.T) {
	state := NewState()
	state.Feed().SetButton(MouseLeft, true)
	if !state.ButtonPressed(MouseLeft) || state.ButtonReleased(MouseLeft) || !state.Button(MouseLeft) {
		test.Fatal("a press is seen as pressed and held")
	}
	state.Feed().EndFrame()
	if state.ButtonPressed(MouseLeft) || !state.Button(MouseLeft) {
		test.Fatal("the press lasts one step; the button stays held")
	}
	state.Feed().SetButton(MouseLeft, false)
	if !state.ButtonReleased(MouseLeft) || state.Button(MouseLeft) {
		test.Fatal("letting go is seen as released")
	}
}

func TestAQuickClickWithinOneStepIsStillAClick(test *testing.T) {
	state := NewState()
	click(state, MouseLeft)
	if !state.ButtonPressed(MouseLeft) || !state.ButtonReleased(MouseLeft) || state.Button(MouseLeft) {
		test.Fatal("a press and a release in the same step are both seen")
	}
}

func TestQuickClicksInOnePlaceCountAsDoubleAndTriple(test *testing.T) {
	state, clock := newStateWithClock()
	state.Feed().MoveCursor(100, 100)
	click(state, MouseLeft)
	if state.Clicks(MouseLeft) != 1 {
		test.Fatalf("first click, got %d", state.Clicks(MouseLeft))
	}
	state.Feed().EndFrame()
	clock.now = clock.now.Add(200 * time.Millisecond)
	state.Feed().MoveCursor(102, 101)
	click(state, MouseLeft)
	if state.Clicks(MouseLeft) != 2 {
		test.Fatalf("a second click soon after, close by, makes a double click; got %d", state.Clicks(MouseLeft))
	}
	state.Feed().EndFrame()
	clock.now = clock.now.Add(200 * time.Millisecond)
	click(state, MouseLeft)
	if state.Clicks(MouseLeft) != 3 {
		test.Fatalf("triple click, got %d", state.Clicks(MouseLeft))
	}
	state.Feed().EndFrame()
	if state.Clicks(MouseLeft) != 0 {
		test.Fatal("no press this step, no clicks")
	}
}

func TestSlowOrDistantClicksStartAgain(test *testing.T) {
	state, clock := newStateWithClock()
	click(state, MouseLeft)
	state.Feed().EndFrame()
	clock.now = clock.now.Add(time.Second)
	click(state, MouseLeft)
	if state.Clicks(MouseLeft) != 1 {
		test.Fatal("too slow for a double click")
	}
	state.Feed().EndFrame()
	clock.now = clock.now.Add(100 * time.Millisecond)
	state.Feed().MoveCursor(50, 0)
	click(state, MouseLeft)
	if state.Clicks(MouseLeft) != 1 {
		test.Fatal("too far for a double click")
	}
	state.Feed().EndFrame()
	clock.now = clock.now.Add(100 * time.Millisecond)
	click(state, MouseRight)
	if state.Clicks(MouseRight) != 1 {
		test.Fatal("another button starts a new count")
	}
}

func TestARepeatedKeyIsTypedAgainAndCharactersAreKept(test *testing.T) {
	state := NewState()
	state.Feed().SetKey(KeyBackspace, true)
	if !state.Typed(KeyBackspace) {
		test.Fatal("a press types the key")
	}
	state.Feed().EndFrame()
	if state.Typed(KeyBackspace) {
		test.Fatal("holding without a repeat does not type again")
	}
	state.Feed().RepeatKey(KeyBackspace)
	if !state.Typed(KeyBackspace) || state.Pressed(KeyBackspace) {
		test.Fatal("a system repeat types the key but is not a new press")
	}
	state.Feed().AddCharacter('ñ')
	state.Feed().AddCharacter('o')
	if state.TypedText() != "ño" {
		test.Fatalf("got %q", state.TypedText())
	}
	state.Feed().EndFrame()
	if state.TypedText() != "" {
		test.Fatal("characters last one step")
	}
}

// A field of many lines puts each Enter where it was typed among the characters, even when
// several lines arrive in one step, as a fast typist or a test sends them.
func TestEnterIsALineBreakAmongTheCharactersTyped(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.AddCharacter('a')
	feed.SetKey(KeyEnter, true)
	feed.SetKey(KeyEnter, false)
	feed.AddCharacter('b')
	feed.SetKey(KeyEnter, true)
	feed.RepeatKey(KeyEnter)
	if got := state.TypedTextWithLineBreaks(); got != "a\nb\n\n" {
		test.Fatalf("with line breaks: %q", got)
	}
	if got := state.TypedText(); got != "ab" {
		test.Fatalf("a field of one line sees no line break: %q", got)
	}
}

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

type memoryClipboard struct{ text string }

func (clipboard *memoryClipboard) ClipboardText() string        { return clipboard.text }
func (clipboard *memoryClipboard) SetClipboardText(text string) { clipboard.text = text }

func TestTheClipboardAndTheCursorShapeGoThroughTheState(test *testing.T) {
	state := NewState()
	state.SetClipboardText("lost")
	if state.ClipboardText() != "" {
		test.Fatal("without a clipboard, nothing is kept")
	}
	state.Clipboard = &memoryClipboard{}
	state.SetClipboardText("Faro")
	if state.ClipboardText() != "Faro" {
		test.Fatal("the clipboard keeps the text")
	}
	state.SetCursorShape(CursorText)
	state.Feed().EndFrame()
	if state.CursorShape() != CursorText {
		test.Fatal("the cursor shape stays until changed")
	}
}

func TestFrameRequestsKeepTheEarliest(test *testing.T) {
	state := NewState()
	now := time.Date(2026, 10, 12, 12, 0, 0, 0, time.UTC)
	state.Now = func() time.Time { return now }
	if _, wanted := state.Feed().TakeFrameRequest(); wanted {
		test.Fatal("no request made")
	}
	state.RequestFrame(500 * time.Millisecond)
	state.RequestFrame(200 * time.Millisecond)
	state.RequestFrame(time.Second)
	now = now.Add(50 * time.Millisecond)
	if delay, wanted := state.Feed().TakeFrameRequest(); !wanted || delay != 150*time.Millisecond {
		test.Fatalf("got %v, %v", delay, wanted)
	}
	if _, wanted := state.Feed().TakeFrameRequest(); wanted {
		test.Fatal("a request is taken once")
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
// go of all of it, the last keys too, and the next frame sees the change.
func TestReleasingEverythingLetsGoOfEveryKeyAndButton(test *testing.T) {
	state := NewState()
	for _, key := range []Key{KeyA, KeySuper, KeyF12} {
		state.Feed().SetKey(key, true)
	}
	state.Feed().SetButton(MouseRight, true)
	state.Feed().SetPadButton(PadStart, true)
	state.Feed().EndFrame()
	state.Feed().ReleaseEverything()
	if state.AnyHeld() {
		test.Error("something is still held")
	}
	if !state.Feed().HasInput() {
		test.Error("letting go is input: what showed it held must be drawn again")
	}
	if !state.ButtonReleased(MouseRight) {
		test.Error("the mouse button was released in this step")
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

// A copy (Unclaimed) shares its state's requests: the window has one whole screen, whichever part
// of the program asks for it.
func TestAFullscreenRequestStaysUntilChangedAndIsSharedWithACopy(test *testing.T) {
	state := NewState()
	if state.Fullscreen() {
		test.Fatal("a new state asks for fullscreen")
	}
	state.SetFullscreen(true)
	state.Feed().EndFrame()
	copied := state.Unclaimed()
	if !state.Fullscreen() || !copied.Fullscreen() {
		test.Fatal("the request does not last the frame, or does not travel with a copy")
	}
	copied.SetFullscreen(false)
	if state.Fullscreen() {
		test.Fatal("a request through the copy did not reach the state it was made from")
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

// tap presses a key and lets it go, then ends the frame, a step later on the clock.
func tap(state *State, clock *fakeClock, key Key) {
	state.Feed().SetKey(key, true)
	state.Feed().SetKey(key, false)
	state.Feed().EndFrame()
	clock.now = clock.now.Add(100 * time.Millisecond)
}

// A key pressed twice quickly, nothing between, is pressed twice, as IntelliJ's double Shift:
// once, too slowly, or with another key between, it is not; and a third press starts again.
func TestAKeyPressedTwiceQuicklyIsPressedTwice(test *testing.T) {
	state, clock := newStateWithClock()
	tap(state, clock, KeyShift)
	state.Feed().SetKey(KeyShift, true)
	if !state.PressedTwice(KeyShift) {
		test.Fatal("Shift pressed twice in 100 ms is not pressed twice")
	}
	state.Feed().SetKey(KeyShift, false)
	state.Feed().EndFrame()
	if state.PressedTwice(KeyShift) {
		test.Error("pressed twice lasts past its frame")
	}
	tap(state, clock, KeyShift)
	if state.PressedTwice(KeyShift) {
		test.Error("a third press counts as pressed twice again")
	}
	clock.now = clock.now.Add(time.Second)
	tap(state, clock, KeyShift)
	clock.now = clock.now.Add(time.Second)
	state.Feed().SetKey(KeyShift, true)
	state.Feed().SetKey(KeyShift, false)
	if state.PressedTwice(KeyShift) {
		test.Error("Shift pressed twice a second apart is pressed twice")
	}
	state.Feed().EndFrame()
	clock.now = clock.now.Add(time.Second)
	tap(state, clock, KeyShift)
	tap(state, clock, KeyA)
	state.Feed().SetKey(KeyShift, true)
	if state.PressedTwice(KeyShift) {
		test.Error("Shift, A, Shift is Shift pressed twice")
	}
}

// TypedText is read every frame, and most frames type nothing: reading it then must cost nothing.
func TestReadingNoTypedTextAllocatesNothing(test *testing.T) {
	state := NewState()
	if allocations := testing.AllocsPerRun(100, func() { _ = state.TypedText() }); allocations != 0 {
		test.Errorf("reading no typed text allocates %v times", allocations)
	}
}
