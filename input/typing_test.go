package input

import (
	"testing"
	"time"
)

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
