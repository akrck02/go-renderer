package grapheme

import "unicode"

// EndsConjunct tells whether text[index] is a consonant joined to the one before it by a virama,
// as ra in «प्र»: Unicode 15.1 keeps such a conjunct in one cluster (UAX #29, rule GB9c). Between
// the two consonants come one or more viramas (isConjunctLinker) and any marks or joiners, which
// stand here for Unicode's InCB=Extend: the few marks they differ by are not written in a
// conjunct.
func EndsConjunct(text []rune, index int) bool {
	if !unicode.Is(conjunctConsonants, text[index]) {
		return false
	}
	linked := false
	for before := index - 1; before >= 0; before-- {
		switch character := text[before]; {
		case isConjunctLinker(character):
			linked = true
		case IsMark(character) || character == ZeroWidthJoiner:
		default:
			return linked && unicode.Is(conjunctConsonants, character)
		}
	}
	return false
}

// isConjunctLinker tells a virama that joins two consonants into a conjunct (Unicode's
// InCB=Linker): Devanagari's, Bengali's, Gujarati's, Oriya's, Telugu's and Malayalam's.
func isConjunctLinker(character rune) bool {
	switch character {
	case 0x094D, 0x09CD, 0x0ACD, 0x0B4D, 0x0C4D, 0x0D4D:
		return true
	}
	return false
}

// conjunctConsonants are the consonants a virama joins (Unicode's InCB=Consonant, from
// DerivedCoreProperties.txt 15.1), in the scripts of isConjunctLinker.
var conjunctConsonants = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0x0915, Hi: 0x0939, Stride: 1}, {Lo: 0x0958, Hi: 0x095F, Stride: 1},
		{Lo: 0x0978, Hi: 0x097F, Stride: 1}, {Lo: 0x0995, Hi: 0x09A8, Stride: 1},
		{Lo: 0x09AA, Hi: 0x09B0, Stride: 1}, {Lo: 0x09B2, Hi: 0x09B2, Stride: 1},
		{Lo: 0x09B6, Hi: 0x09B9, Stride: 1}, {Lo: 0x09DC, Hi: 0x09DD, Stride: 1},
		{Lo: 0x09DF, Hi: 0x09DF, Stride: 1}, {Lo: 0x09F0, Hi: 0x09F1, Stride: 1},
		{Lo: 0x0A95, Hi: 0x0AA8, Stride: 1}, {Lo: 0x0AAA, Hi: 0x0AB0, Stride: 1},
		{Lo: 0x0AB2, Hi: 0x0AB3, Stride: 1}, {Lo: 0x0AB5, Hi: 0x0AB9, Stride: 1},
		{Lo: 0x0AF9, Hi: 0x0AF9, Stride: 1}, {Lo: 0x0B15, Hi: 0x0B28, Stride: 1},
		{Lo: 0x0B2A, Hi: 0x0B30, Stride: 1}, {Lo: 0x0B32, Hi: 0x0B33, Stride: 1},
		{Lo: 0x0B35, Hi: 0x0B39, Stride: 1}, {Lo: 0x0B5C, Hi: 0x0B5D, Stride: 1},
		{Lo: 0x0B5F, Hi: 0x0B5F, Stride: 1}, {Lo: 0x0B71, Hi: 0x0B71, Stride: 1},
		{Lo: 0x0C15, Hi: 0x0C28, Stride: 1}, {Lo: 0x0C2A, Hi: 0x0C39, Stride: 1},
		{Lo: 0x0C58, Hi: 0x0C5A, Stride: 1}, {Lo: 0x0D15, Hi: 0x0D3A, Stride: 1},
	},
}
