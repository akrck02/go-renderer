package grapheme

import "testing"

// A letter and an accent written apart are the letter with its accent, as Unicode's NFC writes
// them, and so are the two halves of a two-part vowel sign, whose second half is a spacing mark
// (Bengali's ো is ে and া); an accent with no such letter, or a character that is no mark,
// composes nothing.
func TestALetterAndAMarkComposeAsUnicodeWritesThem(test *testing.T) {
	cases := []struct {
		letter, mark, composed rune
		found                  bool
	}{
		{'e', 0x0301, 'é', true},
		{'E', 0x0300, 'È', true},
		{'n', 0x0303, 'ñ', true},
		{'ẹ', 0x0302, 'ệ', true},       // a second mark, in canonical order
		{0x09C7, 0x09BE, 0x09CB, true}, // Bengali e + aa = o
		{0x0B47, 0x0B3E, 0x0B4B, true}, // Oriya e + aa = o
		{0x0BC6, 0x0BBE, 0x0BCA, true}, // Tamil e + aa = o
		{0x0B92, 0x0BD7, 0x0B94, true}, // Tamil letter o + au length mark = letter au
		{0x0CC6, 0x0CC2, 0x0CCA, true}, // Kannada e + uu = o
		{0x0D46, 0x0D3E, 0x0D4A, true}, // Malayalam e + aa = o
		{0x0DD9, 0x0DCF, 0x0DDC, true}, // Sinhala kombuva + aela-pilla = kombuva haa aela-pilla
		{0x1B05, 0x1B35, 0x1B06, true}, // Balinese a + tedung = aa
		{'e', 0x0331, 0, false},        // e with a macron below has no character of its own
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
