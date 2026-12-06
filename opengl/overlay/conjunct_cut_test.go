package overlay

import "testing"

// A consonant, a virama and a consonant are one written syllable in Devanagari and its sister
// scripts: «प्र» (pra) is pa, the virama that silences its vowel, and ra. Unicode keeps such a
// conjunct in one grapheme cluster since 15.1 (UAX #29, rule GB9c), so a text cut to fit must not
// end in a silenced half of it. With Noto Sans Devanagari among the system's fonts, as on
// Android, "प्रकाश प्रकाश" ("light, light") fitted into 20 pixels at size 13 comes out "प्…".
func TestATextIsNeverCutInsideAnIndicConjunct(test *testing.T) {
	test.Skip("hunter: fitText cuts a Devanagari conjunct after its virama («प्र» to «प्…»), which Unicode 15.1's GB9c keeps in one cluster (severity 2, pre-existing)")
	conjunct := []rune("प्र") // pa, virama, ra
	if startsCluster(conjunct, 2, 0) {
		test.Fatalf("a text may be cut between %U %U and %U", conjunct[0], conjunct[1], conjunct[2])
	}
}
