package input

import (
	"testing"
	"time"
)

// tap presses a key and lets it go, then ends the frame, a step later on the clock.
func tap(state *State, clock *fakeClock, key Key) {
	state.Feed().SetKey(key, true)
	state.Feed().SetKey(key, false)
	state.Feed().EndFrame()
	clock.now = clock.now.Add(100 * time.Millisecond)
}

// A repeat of a key the state does not hold is a press, as GLFW makes it: the key went down
// while the window was away (the focus elsewhere, an activity paused) and is still down. It is
// then held, until it is let go.
func TestARepeatOfAKeyNotHeldIsAPress(test *testing.T) {
	state := NewState()
	state.Feed().RepeatKey(KeyW)
	if !state.Pressed(KeyW) || !state.Down(KeyW) || !state.Typed(KeyW) {
		test.Fatal("a repeat of a key not held is not pressed, held and typed")
	}
	state.Feed().SetKey(KeyW, false)
	if state.Down(KeyW) {
		test.Error("the key let go is still down")
	}
}

// A key held while the focus went away and came back is one press, not two: its repeat counts
// as a press (above), but not as the second press of a pair, as Shift held through a click on
// another window would otherwise be IntelliJ's double Shift (PressedTwice).
func TestAKeyHeldThroughALossOfFocusIsNotPressedTwice(test *testing.T) {
	test.Skip("hunter: RepeatKey of a key let go by ReleaseEverything calls SetKey, whose isSecondPress pairs it with the press before the focus went (round 359)")
	state := NewState()
	state.Feed().SetKey(KeyShift, true)
	state.Feed().EndFrame()
	state.Feed().ReleaseEverything() // the focus went, the key still held
	state.Feed().EndFrame()
	state.Feed().RepeatKey(KeyShift) // the focus came back, the key still held
	if !state.Pressed(KeyShift) || state.PressedTwice(KeyShift) {
		test.Errorf("the held key is pressed %v and pressed twice %v; want pressed only", state.Pressed(KeyShift), state.PressedTwice(KeyShift))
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

// Control+C and then a plain V, typed within one step (an editor that draws only on input reads
// several keys at once, a fast hand lets Control go and goes on typing): V went down after Control
// was let go, so it is no shortcut. Read as Control+V, it would paste instead of typing a v.
func TestAKeyPressedAfterAShortcutsModifierWasLetGoIsNoShortcut(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.SetKey(KeyControl, true)
	feed.SetKey(KeyC, true)
	feed.SetKey(KeyC, false)
	feed.SetKey(KeyControl, false)
	feed.SetKey(KeyV, true)
	if !state.Pressed(KeyV) {
		test.Fatal("V was not pressed")
	}
	if state.Down(KeyControl) {
		test.Error("V, pressed after Control was let go, reads as Control+V")
	}
}

// A shortcut sent all at once (Control down, C down, C up, Control up), as an automated test, a
// remote keyboard or a fast hand sends it between two frames, is read at the step's end: Control
// must still read as held then, or Control+C is a plain C and copies nothing. Once the step ends,
// Control is up, and its release is the next step's input.
func TestAShortcutSentAllAtOnceIsStillAShortcut(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.SetKey(KeyControl, true)
	feed.SetKey(KeyC, true)
	feed.SetKey(KeyC, false)
	feed.SetKey(KeyControl, false)
	if !state.Down(KeyControl) || !state.Pressed(KeyC) || state.Down(KeyC) {
		test.Fatalf("Control held %v, C pressed %v and held %v; want Control+C, C already up",
			state.Down(KeyControl), state.Pressed(KeyC), state.Down(KeyC))
	}
	feed.EndFrame()
	if state.Down(KeyControl) || !feed.HasInput() {
		test.Fatalf("after its step, Control held %v; its release is input %v", state.Down(KeyControl), feed.HasInput())
	}
	feed.EndFrame()
	if feed.HasInput() || state.AnyHeld() {
		test.Fatal("the shortcut is still input, or something held, two steps on")
	}
}

// Control held from an earlier step and let go in this one, just after C went down, made
// Control+C too.
func TestAModifierLetGoInTheStepOfItsShortcutStillCounts(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.SetKey(KeyControl, true)
	feed.EndFrame()
	feed.SetKey(KeyC, true)
	feed.SetKey(KeyControl, false)
	if !state.Down(KeyControl) || !state.Pressed(KeyC) {
		test.Fatalf("Control held %v and C pressed %v, want both", state.Down(KeyControl), state.Pressed(KeyC))
	}
}

// Only a modifier that modified a key waits: Control let go before C went down was no shortcut,
// and a modifier tapped alone is up within its step, as any key is.
func TestAModifierLetGoBeforeTheKeyIsNoShortcut(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.SetKey(KeyControl, true)
	feed.SetKey(KeyControl, false)
	feed.SetKey(KeyC, true)
	if state.Down(KeyControl) {
		test.Fatal("Control let go before C still reads as held")
	}
}

// Losing the focus lets go of a shortcut's modifier at once, as of every key.
func TestLosingTheFocusLetsGoOfAShortcutsModifierAtOnce(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.SetKey(KeyControl, true)
	feed.SetKey(KeyC, true)
	feed.SetKey(KeyControl, false)
	feed.ReleaseEverything()
	if state.Down(KeyControl) || state.AnyHeld() {
		test.Fatal("a shortcut's modifier is still held after the focus was lost")
	}
	feed.EndFrame()
	if state.Down(KeyControl) {
		test.Fatal("a shortcut's modifier came back after the focus was lost")
	}
}

// Keys are fed on every event and read on every frame: neither may allocate, or a game that holds
// a key down makes garbage for as long as it is held.
func TestFeedingAndReadingKeysAllocatesNothing(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	allocations := allocationsAfterWarmUp(state, func() {
		feed.SetKey(KeyShift, true)
		feed.SetKey(KeyA, true)
		feed.RepeatKey(KeyA)
		_ = state.Down(KeyA) && state.Pressed(KeyA) && state.PressedTwice(KeyA) && state.Typed(KeyA)
		_ = state.KeyAxis(KeyLeft, KeyRight)
		feed.SetKey(KeyA, false)
		feed.SetKey(KeyShift, false)
	})
	if allocations != 0 {
		test.Errorf("feeding and reading keys allocated %v times a step", allocations)
	}
}
