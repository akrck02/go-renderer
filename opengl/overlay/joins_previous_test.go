package overlay

import "testing"

// fitText cuts a text only between grapheme clusters. Each kind of character that belongs to the
// cluster before it keeps the cut away, after whatever letter or emoji it follows; a letter after
// a letter starts a cluster of its own.
func TestACharacterThatJoinsThePreviousOneIsNeverCutBefore(test *testing.T) {
	cases := []struct {
		name string
		text string
		cut  bool
	}{
		{"an accent written apart", "é", false},
		{"a vowel sign that takes room", "का", false},
		{"Thai's am", "ทำ", false},
		{"a variation selector", "❤️", false},
		{"a skin tone", "\U0001F44D\U0001F3FD", false},
		{"a letter after a joiner", "\U0001F468‍\U0001F469", false},
		{"a letter after a letter", "ab", true},
	}
	for _, each := range cases {
		characters := []rune(each.text)
		if got := startsCluster(characters, len(characters)-1, 0); got != each.cut {
			test.Errorf("%s: a cut before %U is allowed %v, want %v", each.name, characters[len(characters)-1], got, each.cut)
		}
	}
}
