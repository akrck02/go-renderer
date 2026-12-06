package android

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
	test.Skip("hunter: accentComposer.typed returns nothing for a control character and keeps the dead key's accent waiting, so ´ then Enter (or Backspace, Tab, Escape) then e types é: after a line break, or after the person took the accent back (severity 2, pre-existing)")
	const enter, backspace, tab = '\n', 0x08, '\t'
	for _, control := range []int32{enter, backspace, tab} {
		if typed := typedAll(deadKey(0x301), control, 'e'); strings.HasSuffix(typed, "é") {
			test.Errorf("´ then %U then e types %q: the accent went past the control key", control, typed)
		}
	}
}
