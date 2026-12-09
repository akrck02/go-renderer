package grapheme

import "testing"

// arabicNumberSign is U+0600, written under the digits after it.
const arabicNumberSign = 0x0600

// A prepended mark joins whatever comes after it, but a control or a line break, which a cluster
// never takes in; a character that is no prepended mark joins nothing after it.
func TestAPrependedMarkJoinsWhatFollowsButALineBreak(test *testing.T) {
	for _, follows := range []rune{'1', 0x0661, 'a'} {
		if !PrependsTo(arabicNumberSign, follows) {
			test.Errorf("the number sign does not join %U", follows)
		}
	}
	for _, follows := range []rune{'\n', '\t', 0x7f, lineSeparator, paragraphSeparator} {
		if PrependsTo(arabicNumberSign, follows) {
			test.Errorf("the number sign joins %U", follows)
		}
	}
	if PrependsTo('1', '2') || PrependsTo(0x0606, '1') {
		test.Error("a character that is no prepended mark joins what follows")
	}
}
