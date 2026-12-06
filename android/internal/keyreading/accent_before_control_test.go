package keyreading

import (
	"strings"
	"testing"
)

// Hunter q, round 115: a dead key's accent waits for the next character, and control characters
// (Enter's '\n', Backspace, Tab, Escape) type nothing. The key loop (queueReader.key) passes every
// key's character to the composer, and Enter's line break comes apart, from SetKey. Read, not run
// on a phone.

// The accent of a dead key does not jump over a control key onto the letter after it: ´, Enter, e
// is not a line break then "é", nor is ´, Backspace, e an "é" the person took back. Android's own
// text fields write the accent before the line break, and Backspace deletes it.
func TestAnAccentDoesNotGoOnALetterPastAControlKey(test *testing.T) {
	const enter, backspace, tab = '\n', 0x08, '\t'
	for _, control := range []int32{enter, backspace, tab} {
		if typed := typedAll(deadKey(0x301), control, 'e'); strings.HasSuffix(typed, "é") {
			test.Errorf("´ then %U then e types %q: the accent went past the control key", control, typed)
		}
	}
}

// Enter and Tab write the waiting accent before themselves; Backspace and Escape take it back, and
// a key that types nothing (Shift, for a capital) leaves it waiting.
func TestAControlKeyEndsAWaitingAccentAsAndroidsFieldsDo(test *testing.T) {
	const enter, tab, backspace, escape, nothing = '\n', '\t', 0x08, 0x1b, 0
	for _, each := range []struct {
		keys []int32
		want string
	}{
		{[]int32{deadKey(0x301), enter, 'e'}, "´e"},
		{[]int32{deadKey(0x301), tab, 'e'}, "´e"},
		{[]int32{deadKey(0x301), backspace, 'e'}, "e"},
		{[]int32{deadKey(0x301), escape, 'e'}, "e"},
		{[]int32{deadKey(0x301), nothing, 'E'}, "É"},
		{[]int32{'a', enter, 'e'}, "ae"},
	} {
		if typed := typedAll(each.keys...); typed != each.want {
			test.Errorf("%U types %q, want %q", each.keys, typed, each.want)
		}
	}
}

// A Backspace that takes a waiting accent back says so, once: the field must not also delete the
// letter before it. With no accent waiting, Backspace is a Backspace.
func TestBackspaceTakesAWaitingAccentBackOnce(test *testing.T) {
	var composer accentComposer
	composer.typed(deadKey(0x301))
	if !composer.takeBack() {
		test.Error("a waiting accent was not taken back")
	}
	if composer.takeBack() {
		test.Error("a second Backspace took back an accent that was gone")
	}
}

// Android names a dead key's accent by a spacing accent (´ for Alt+E on the emulator's keyboard,
// read there) or a modifier letter (ˋ), not by the combining accent its keyboard map writes: each
// still goes on the next letter.
func TestADeadKeyNamedByItsSpacingAccentComposes(test *testing.T) {
	for _, each := range []struct {
		accent rune
		letter int32
		want   string
	}{
		{'´', 'e', "é"},
		{'^', 'o', "ô"},
		{'¨', 'u', "ü"},
		{0x2cb, 'a', "à"},
		{'~', 'n', "ñ"},
	} {
		if typed := typedAll(deadKey(each.accent), each.letter); typed != each.want {
			test.Errorf("a dead key of %U then %c types %q, want %q", each.accent, each.letter, typed, each.want)
		}
	}
	if typed := typedAll(deadKey('´'), '\n'); typed != "´" {
		test.Errorf("a dead key of ´ then Enter types %q, want the accent alone", typed)
	}
}
