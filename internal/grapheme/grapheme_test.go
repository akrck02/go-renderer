package grapheme

import (
	"testing"
	"unicode"
)

// IsMark, IsSpacingMark and PrependsTo skip Unicode's tables below a first code point, where most
// of an interface's text lies: no mark or prepended mark may lie below it, or it would be told
// apart from the letter it belongs to.
func TestNoMarkLiesBeforeTheFastPaths(test *testing.T) {
	for character := rune(0); character < firstCombiningMark; character++ {
		if unicode.In(character, unicode.Mn, unicode.Me, unicode.Mc) {
			test.Fatalf("%U is a mark before firstCombiningMark", character)
		}
	}
	for character := rune(0); character < firstPrependedMark; character++ {
		if unicode.Is(prependedMarks, character) {
			test.Fatalf("%U is a prepended mark before firstPrependedMark", character)
		}
	}
}

// A flag is two regional indicators: counting them in a row tells an odd one, half a flag.
func TestRegionalIndicatorsAreCountedInARow(test *testing.T) {
	run := 0
	for _, character := range "🇪🇸🇫" {
		run = RegionalRunAfter(character, run)
	}
	if run != 3 {
		test.Fatalf("three regional indicators in a row counted %d", run)
	}
	if RegionalRunAfter('a', run) != 0 {
		test.Fatal("a letter does not end a run of regional indicators")
	}
}
