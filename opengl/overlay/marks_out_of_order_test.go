package overlay

import (
	"slices"
	"testing"
)

// Hunter q, round 227: appendRunes promises that "a letter and an accent written apart are
// appended as one character when Unicode has it". It composes each mark with the character just
// before, so it does when the marks come in Unicode's canonical order, but not when a mark below
// comes after one above (as some keyboards type ệ), nor when a mark Unicode cannot compose sits
// between the letter and one it can: NFC reorders and composes both, and has the character.

// Marks typed out of Unicode's order, or past a mark with no composed letter, still compose with
// their letter as NFC composes them.
func TestMarksOutOfOrderComposeAsUnicodeHasThem(test *testing.T) {
	test.Skip("hunter: appendRunes composes a mark only with the character just before it, so marks out of canonical order stay apart (round 227)")
	cases := []struct {
		text string
		want []rune
	}{
		{"e\u0302\u0323", []rune{0x1EC7}},         // circumflex, then dot below: NFC gives ệ
		{"e\u0331\u0301", []rune{0x00E9, 0x0331}}, // macron below has no composed e, the acute does
	}
	for _, testCase := range cases {
		if got := appendRunes(nil, testCase.text); !slices.Equal(got, testCase.want) {
			test.Errorf("%+q is appended as %U, want %U as NFC writes it", testCase.text, got, testCase.want)
		}
	}
}
