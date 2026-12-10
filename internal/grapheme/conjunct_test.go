package grapheme

import "testing"

// Devanagari's ka, pa, ra and ssa, its virama and its vowel sign aa, and Tamil's virama.
const (
	devanagariKa     = 0x0915
	devanagariPa     = 0x092A
	devanagariRa     = 0x0930
	devanagariSsa    = 0x0937
	devanagariVirama = 0x094D
	devanagariAa     = 0x093E
	tamilVirama      = 0x0BCD
)

// A consonant joined by a virama to the one before it ends a conjunct, with any joiner or mark
// between them; a consonant with no virama before it, a virama with no consonant before it, or a
// virama of a script that writes no conjuncts this way (Tamil's) does not.
func TestAConsonantAfterAViramaEndsAConjunct(test *testing.T) {
	for _, each := range []struct {
		name string
		text []rune
		ends bool
	}{
		{"pra", []rune{devanagariPa, devanagariVirama, devanagariRa}, true},
		{"ksha with a joiner", []rune{devanagariKa, devanagariVirama, ZeroWidthJoiner, devanagariSsa}, true},
		{"two viramas", []rune{devanagariKa, devanagariVirama, devanagariVirama, devanagariRa}, true},
		{"a vowel sign, no virama", []rune{devanagariKa, devanagariAa, devanagariRa}, false},
		{"a virama first", []rune{'a', devanagariVirama, devanagariRa}, false},
		{"Tamil's virama", []rune{devanagariKa, tamilVirama, devanagariRa}, false},
		{"a virama, then a letter", []rune{devanagariKa, devanagariVirama, 'a'}, false},
	} {
		if ends := EndsConjunct(each.text, len(each.text)-1); ends != each.ends {
			test.Errorf("%s: EndsConjunct = %v, want %v", each.name, ends, each.ends)
		}
	}
	if EndsConjunct([]rune{devanagariRa}, 0) {
		test.Error("the first character ends a conjunct")
	}
}
