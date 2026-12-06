package overlay

import "testing"

// Thai's sara am (ำ, U+0E33) and Lao's am (ຳ, U+0EB3) are vowels written after their consonant,
// with room of their own. Unicode keeps them in the consonant's grapheme cluster as it keeps a
// spacing mark, but they are letters (Lo), not marks (Mc), so grapheme.IsSpacingMark missed them: cutting
// before one changes the word. With a Thai font among the system's fonts, "ทำทำ" ("do, do")
// fitted into 22 pixels at size 13 comes out "ท…".
func TestATextIsNeverCutBeforeAVowelThatUnicodeCountsAsASpacingMark(test *testing.T) {
	for _, syllable := range []string{"ทำ", "ກຳ"} {
		characters := []rune(syllable)
		if startsCluster(characters, 1, 0) {
			test.Errorf("a text may be cut between %U and its vowel %U", characters[0], characters[1])
		}
	}
}

// Unicode lets a text be cut before a few spacing marks, as Myanmar's tall aa (ါ, U+102B) after
// its consonant: the cut stays allowed there, as a line breaker following Unicode cuts.
func TestATextMayBeCutBeforeASpacingMarkUnicodeKeepsApart(test *testing.T) {
	characters := []rune("ခါ")
	if !startsCluster(characters, 1, 0) {
		test.Errorf("a text may not be cut between %U and %U, where Unicode allows it", characters[0], characters[1])
	}
}
