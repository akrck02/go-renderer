package grapheme

//go:generate go run generate_compositions.go

// Composed is the one character Unicode writes a letter and a mark after it as (é for e and
// U+0301; Bengali's ো for ে and the spacing mark া), and whether there is one. A font that holds «é» whole may have no combining
// acute to draw over an «e»: drawing the composed character keeps the accent. Marks written in
// Unicode's canonical order compose one after another (ẹ and U+0302 give ệ).
func Composed(letter, mark rune) (rune, bool) {
	if mark < firstCombiningMark { // most characters, decided where Composed is called
		return 0, false
	}
	composed, found := compositions[[2]rune{letter, mark}] // Unicode's compositions
	return composed, found
}

// Decomposed is the letter and the mark Unicode composes a character from (ẹ and U+0302 for ệ),
// and whether it is composed: Composed undone. A mark typed after a letter written whole is put
// among the letter's own marks this way, as NFC does.
func Decomposed(character rune) (letter, mark rune, found bool) {
	pair, found := decompositions[character]
	return pair[0], pair[1], found
}

// decompositions are the compositions the other way round, made once from them.
var decompositions = func() map[rune][2]rune {
	reversed := make(map[rune][2]rune, len(compositions))
	for pair, composed := range compositions {
		reversed[composed] = pair
	}
	return reversed
}()

// CombiningClass is a mark's canonical combining class, the number NFC orders marks by (220 for
// U+0323, the dot below, 230 for U+0302, the circumflex), or 0 for a letter and most characters.
// Two marks after a letter are put in the order of their classes before they compose, so a dot
// below typed after a circumflex still makes ệ.
func CombiningClass(character rune) uint8 {
	if character < firstCombiningMark { // most characters, and every one has class 0
		return 0
	}
	return combiningClasses[character] // a character not in the table has class 0
}
