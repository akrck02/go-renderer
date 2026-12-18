package grapheme

import (
	"testing"
	"unicode"
	"unicode/utf8"
)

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

// A character written whole decomposes into the letter and the mark it is composed from, and
// composing them back gives it again; a character that is not composed decomposes into nothing.
func TestAComposedCharacterDecomposesIntoItsLetterAndMark(test *testing.T) {
	letter, mark, found := Decomposed('ệ')
	if letter != 'ẹ' || mark != 0x0302 || !found {
		test.Errorf("Decomposed(ệ) = %q, %U, %v; want ẹ, U+0302, true", letter, mark, found)
	}
	if _, _, found := Decomposed('e'); found {
		test.Error("e decomposes, though it is not composed")
	}
	for pair, composed := range compositions {
		if letter, mark, _ := Decomposed(composed); letter != pair[0] || mark != pair[1] {
			test.Errorf("%U decomposes into %U and %U, want %U and %U", composed, letter, mark, pair[0], pair[1])
		}
	}
}

// Marks carry Unicode's canonical combining class, the order NFC puts them in after a letter:
// below (220) before above (230). Letters and characters that are no mark have class 0.
func TestAMarkHasTheCombiningClassUnicodeGivesIt(test *testing.T) {
	cases := []struct {
		character rune
		class     uint8
	}{
		{0x0323, 220}, // dot below
		{0x0331, 220}, // macron below
		{0x0302, 230}, // circumflex
		{0x0301, 230}, // acute
		{0x093C, 7},   // Devanagari nukta
		{'e', 0},
		{0x09BE, 0}, // Bengali aa, a spacing mark
	}
	for _, testCase := range cases {
		if class := CombiningClass(testCase.character); class != testCase.class {
			test.Errorf("CombiningClass(%U) = %d, want %d", testCase.character, class, testCase.class)
		}
	}
}

// Every character with a combining class of its own sits at or past firstCombiningMark, which
// CombiningClass answers below without the table.
func TestEveryClassOfTheTableIsPastTheFirstCombiningMark(test *testing.T) {
	for character := range combiningClasses {
		if character < firstCombiningMark {
			test.Errorf("%U has a combining class but CombiningClass answers 0 for it", character)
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

// Every composition in the table joins a mark to its letter, and Composed finds each: a mark below
// firstCombiningMark, which Composed answers without the table, would never be found.
func TestComposedFindsEveryCompositionOfTheTable(test *testing.T) {
	for pair, composed := range compositions {
		letter, mark := pair[0], pair[1]
		if !unicode.In(mark, unicode.Mn, unicode.Mc, unicode.Me) {
			test.Errorf("%U composes %U with %U, which is no mark", composed, letter, mark)
		}
		if found, isFound := Composed(letter, mark); !isFound || found != composed {
			test.Errorf("Composed(%U, %U) = %U, %v; the table says %U", letter, mark, found, isFound, composed)
		}
		if !utf8.ValidRune(composed) || composed == letter {
			test.Errorf("%U with %U composes to %U", letter, mark, composed)
		}
	}
}
