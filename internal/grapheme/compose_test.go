package grapheme

import "testing"

// A letter and an accent written apart are the letter with its accent, as Unicode's NFC writes
// them; an accent with no such letter, or a character that is no mark, composes nothing.
func TestALetterAndAMarkComposeAsUnicodeWritesThem(test *testing.T) {
	cases := []struct {
		letter, mark, composed rune
		found                  bool
	}{
		{'e', 0x0301, 'é', true},
		{'E', 0x0300, 'È', true},
		{'n', 0x0303, 'ñ', true},
		{'ẹ', 0x0302, 'ệ', true}, // a second mark, in canonical order
		{'e', 0x0331, 0, false},  // e with a macron below has no character of its own
		{'e', 'f', 0, false},
	}
	for _, testCase := range cases {
		composed, found := Composed(testCase.letter, testCase.mark)
		if composed != testCase.composed || found != testCase.found {
			test.Errorf("Composed(%q, %U) = %q, %v; want %q, %v", testCase.letter, testCase.mark, composed, found, testCase.composed, testCase.found)
		}
	}
}

// The table holds only what NFC composes: not a character Unicode excludes from composition
// (CompositionExclusions.txt, as क़ for क and a nukta, kept apart in NFC), nor one whose own
// decomposition starts with a combining mark (U+0344, the Greek dialytika with tonos).
func TestTheTableLeavesOutWhatNFCNeverComposes(test *testing.T) {
	const ka, nukta, diaeresis, acute = 0x0915, 0x093C, 0x0308, 0x0301
	for _, pair := range [][2]rune{{ka, nukta}, {diaeresis, acute}} {
		if composed, found := Composed(pair[0], pair[1]); found {
			test.Errorf("%U with %U composes to %U, which NFC never makes", pair[0], pair[1], composed)
		}
	}
}
