package deadkeys

import (
	"testing"
	"unicode"
)

// NFC never composes to a character whose decomposition begins with a combining mark (a
// non-starter decomposition, as U+0344, the Greek dialytika with tonos, is): such a character is
// in Unicode's Full_Composition_Exclusion, though not in CompositionExclusions.txt, the only list
// the generator reads. The table says it holds the compositions NFC makes, so no letter it makes
// is a combining mark, and Android's own fields, which compose with NFC, type none.
func TestTheTableComposesNoCombiningMark(test *testing.T) {
	for pair, composed := range compositions {
		if unicode.Is(unicode.M, composed) {
			test.Errorf("%U with %U composes to the combining mark %U, which NFC never makes", pair[0], pair[1], composed)
		}
	}
}
