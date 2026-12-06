package input

import (
	"strings"
	"testing"
)

// Hunter q, round 102: a whole text typed at once (Feed.TypeText, 27ef330) among the events a
// backend sends one at a time in the same step.

// A text typed at once is not counted against the bound on characters typed one at a time: the
// Enter and the character a person types after a long text a script typed in the same step
// (a test that types a document, then presses Enter) are kept, in order.
func TestCharactersTypedAfterAWholeTextAreKept(test *testing.T) {
	test.Skip("hunter: a whole text typed at once (TypeText) fills the bound on characters typed one at a time, so an Enter or a character that follows it in the same step is dropped once the text is 4096 characters or longer (severity 2, regression 27ef330)")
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

// A text typed at once with the line breaks of a Windows file ("\r\n") breaks its lines as one
// with '\n' does, and leaves no carriage return among the characters for a field to show.
func TestATextWithWindowsLineBreaksTypesNoCarriageReturn(test *testing.T) {
	test.Skip("hunter: TypeText keeps a '\\r' of a \"\\r\\n\" line break as a character, so a field of one line receives \"one\\rtwo\" and one of many \"one\\r\\ntwo\" (severity 1, regression 27ef330)")
	state := NewState()
	state.Feed().TypeText("one\r\ntwo")
	if typed := state.TypedTextWithLineBreaks(); typed != "one\ntwo" {
		test.Errorf("typed with line breaks %q, want %q", typed, "one\ntwo")
	}
	if typed := state.TypedText(); typed != "onetwo" {
		test.Errorf("typed on one line %q, want %q", typed, "onetwo")
	}
}
