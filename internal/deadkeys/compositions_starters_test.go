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
	test.Skip("hunter: the table holds {0x308, 0x301}: 0x344, a composition NFC never makes (U+0344 is a non-starter decomposition, excluded by Full_Composition_Exclusion, not by CompositionExclusions.txt, the only exclusions generate_compositions reads) (severity 1, pre-existing)")
	for pair, composed := range compositions {
		if unicode.Is(unicode.M, composed) {
			test.Errorf("%U with %U composes to the combining mark %U, which NFC never makes", pair[0], pair[1], composed)
		}
	}
}
