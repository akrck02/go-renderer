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
	return composedFromTable(letter, mark)
}

// composedFromTable looks a letter and a mark up in Unicode's compositions.
func composedFromTable(letter, mark rune) (rune, bool) {
	composed, found := compositions[[2]rune{letter, mark}]
	return composed, found
}
