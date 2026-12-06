package input

import (
	"math"
	"strings"
	"testing"
)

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

// A flood of characters in one step (a stuck key, a hostile page) keeps mostCharactersPerStep of
// them, the first ones, instead of growing without limit; the next step takes characters again.
func TestAFloodOfCharactersInOneStepKeepsABoundedText(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	for range 10 * mostCharactersPerStep {
		feed.AddCharacter('a')
	}
	feed.SetKey(KeyEnter, true) // a line break counts against the same bound
	if typed := len(state.TypedTextWithLineBreaks()); typed != mostCharactersPerStep {
		test.Errorf("a flood kept %d characters, want %d", typed, mostCharactersPerStep)
	}
	feed.EndFrame()
	feed.AddCharacter('b')
	if typed := state.TypedText(); typed != "b" {
		test.Errorf("the step after a flood typed %q, want \"b\"", typed)
	}
}

// A whole text typed in one step (a paste a program makes, a test's hand) reaches the step whole,
// however long, before or after a flood of events has filled the step's bound.
func TestATextTypedAtOnceIsKeptWholePastTheEventsBound(test *testing.T) {
	const length = 3 * mostCharactersPerStep
	state := NewState()
	feed := state.Feed()
	feed.TypeText(strings.Repeat("a", length))
	if typed := len(state.TypedText()); typed != length {
		test.Fatalf("a text of %d characters typed at once reached the step as %d", length, typed)
	}
	feed.EndFrame()
	for range 2 * mostCharactersPerStep {
		feed.AddCharacter('b')
	}
	feed.TypeText("harbour")
	if typed := state.TypedText(); !strings.HasSuffix(typed, "harbour") || len(typed) != mostCharactersPerStep+len("harbour") {
		test.Errorf("after a flood a text typed at once reached the step as %q…, %d characters", typed[len(typed)-10:], len(typed))
	}
}

// A lone carriage return, the line break of old Mac files, breaks a line typed at once too.
func TestALoneCarriageReturnTypedAtOnceIsALineBreak(test *testing.T) {
	state := NewState()
	state.Feed().TypeText("one\rtwo\r\r")
	if typed := state.TypedTextWithLineBreaks(); typed != "one\ntwo\n\n" {
		test.Errorf("typed %q, want %q", typed, "one\ntwo\n\n")
	}
}
