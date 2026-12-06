package overlay

import "testing"

// A consonant, a virama and a consonant are one written syllable in Devanagari and its sister
// scripts: «प्र» (pra) is pa, the virama that silences its vowel, and ra. Unicode keeps such a
// conjunct in one grapheme cluster since 15.1 (UAX #29, rule GB9c), so a text cut to fit must not
// end in a silenced half of it. With Noto Sans Devanagari among the system's fonts, as on
// Android, "प्रकाश प्रकाश" ("light, light") fitted into 20 pixels at size 13 comes out "प्…".
func TestATextIsNeverCutInsideAnIndicConjunct(test *testing.T) {
	conjunct := []rune("प्र") // pa, virama, ra
	if startsCluster(conjunct, 2, 0) {
		test.Fatalf("a text may be cut between %U %U and %U", conjunct[0], conjunct[1], conjunct[2])
	}
}

// Only a virama joins two consonants: «पर» (para) is two syllables, and a text may be cut between
// them, as between the conjunct «प्र» and a word after a space.
func TestATextMayBeCutBetweenConsonantsNoViramaJoins(test *testing.T) {
	for _, text := range []string{"पर", "प्र र"} {
		characters := []rune(text)
		last := len(characters) - 1
		if !startsCluster(characters, last, 0) {
			test.Errorf("%q may not be cut before its last consonant %U", text, characters[last])
		}
	}
}
