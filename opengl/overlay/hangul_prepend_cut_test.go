package overlay

import "testing"

// A Hangul syllable may be written as loose letters (jamo): a leading consonant, a vowel and a
// trailing consonant, as an old text or an input method leaves them, drawn by the font as one
// syllable. Cutting between them leaves half a syllable (UAX #29, GB6 to GB8). The cases are
// GraphemeBreakTest.txt's.
func TestATextIsNeverCutInsideAHangulSyllable(test *testing.T) {
	cases := []struct {
		name string
		text string
		cut  bool
	}{
		{"a leading consonant, then a vowel", "가", false},
		{"a leading consonant, then a whole syllable", "ᄀ가", false},
		{"an open syllable, then a trailing consonant", "각", false},
		{"a closed syllable, then a trailing consonant", "각ᆨ", false},
		{"a leading consonant, then a trailing one", "ᄀᆨ", true},
		{"a closed syllable, then a vowel", "각ᅡ", true},
		{"two syllables", "가가", true},
	}
	for _, each := range cases {
		characters := []rune(each.text)
		if got := startsCluster(characters, 1, 0); got != each.cut {
			test.Errorf("%s: a cut between %U and %U is allowed %v, want %v", each.name, characters[0], characters[1], got, each.cut)
		}
	}
}

// A prepended mark, as the Arabic number sign ؀ (U+0600), is written under the digits after it,
// so a text is never cut between them, but it may be before a line break (UAX #29, GB9b).
func TestATextIsNeverCutAfterAPrependedMark(test *testing.T) {
	if startsCluster([]rune("؀١٢"), 1, 0) {
		test.Error("a text may be cut between the Arabic number sign and its digits")
	}
	if !startsCluster([]rune("؀\n"), 1, 0) {
		test.Error("a text may not be cut between the Arabic number sign and a line break")
	}
}
