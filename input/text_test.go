package input

import (
	"strings"
	"testing"
)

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

// TypedText is read every frame, and most frames type nothing: reading it then must cost nothing.
func TestReadingNoTypedTextAllocatesNothing(test *testing.T) {
	state := NewState()
	if allocations := testing.AllocsPerRun(100, func() { _ = state.TypedText() }); allocations != 0 {
		test.Errorf("reading no typed text allocates %v times", allocations)
	}
}

// A text typed at once is not counted against the bound on characters typed one at a time: the
// Enter and the character a person types after a long text a script typed in the same step
// (a test that types a document, then presses Enter) are kept, in order.
func TestCharactersTypedAfterAWholeTextAreKept(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	text := strings.Repeat("a", mostCharactersPerStep)
	feed.TypeText(text)
	feed.SetKey(KeyEnter, true)
	feed.AddCharacter('b')
	if typed, want := state.TypedTextWithLineBreaks(), text+"\nb"; typed != want {
		test.Errorf("the step typed %d characters ending %q, want %d ending %q", len(typed), typed[max(len(typed)-3, 0):], len(want), want[len(want)-3:])
	}
}

// Events one at a time and texts at once come out in the order they were given.
func TestTextsAndKeysTypedInOneStepKeepTheirOrder(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.AddCharacter('x')
	feed.TypeText("harbour")
	feed.SetKey(KeyEnter, true)
	feed.SetKey(KeyEnter, false)
	feed.TypeText("pier\n")
	feed.AddCharacter('y')
	if typed := state.TypedTextWithLineBreaks(); typed != "xharbour\npier\ny" {
		test.Errorf("typed %q", typed)
	}
	if typed := state.TypedText(); typed != "xharbourpiery" {
		test.Errorf("typed on one line %q", typed)
	}
	if !feed.HasInput() {
		test.Error("a step with text typed has no input")
	}
}

// A text typed at once with the line breaks of a Windows file ("\r\n") or an old Mac file (a lone
// '\r') breaks its lines as one with '\n' does, and leaves no carriage return among the characters
// for a field to show.
func TestEveryKindOfLineBreakTypedAtOnceIsOneLineBreak(test *testing.T) {
	for _, each := range []struct{ typed, withLineBreaks, onOneLine string }{
		{"one\r\ntwo", "one\ntwo", "onetwo"},
		{"one\rtwo\r\r", "one\ntwo\n\n", "onetwo"},
		{"\ntwo", "\ntwo", "two"}, // a line break first is no second half of a "\r\n"
	} {
		state := NewState()
		state.Feed().TypeText(each.typed)
		if typed := state.TypedTextWithLineBreaks(); typed != each.withLineBreaks {
			test.Errorf("%q typed with line breaks %q, want %q", each.typed, typed, each.withLineBreaks)
		}
		if typed := state.TypedText(); typed != each.onOneLine {
			test.Errorf("%q typed on one line %q, want %q", each.typed, typed, each.onOneLine)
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

// Typing feeds characters one event at a time: once the step's buffer has grown, typing
// allocates nothing (reading a typed text makes its string, and only on a step that typed).
func TestTypingAllocatesNothingOnceItsBufferHasGrown(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	allocations := allocationsAfterWarmUp(state, func() {
		feed.AddCharacter('a')
		feed.TypeText("bc\r\n")
	})
	if allocations != 0 {
		test.Errorf("typing allocated %v times a step", allocations)
	}
}
