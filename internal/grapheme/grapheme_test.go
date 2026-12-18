package grapheme

import (
	"slices"
	"testing"
	"unicode"
)

// IsMark, isSpacingMark and prependsTo skip Unicode's tables below a first code point, where most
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

// An index outside the text starts no cluster, rather than reading past it: a caller that cuts
// one too far gets "no" back, not a panic deep in a frame. The first character starts one.
func TestAnIndexOutsideTheTextStartsNoCluster(test *testing.T) {
	text := []rune("sea")
	for _, index := range []int{-1, len(text), len(text) + 5} {
		if StartsCluster(text, index) {
			test.Errorf("index %d of a text of %d starts a cluster", index, len(text))
		}
	}
	if !StartsCluster(text, 0) || !StartsCluster(nil, 0) {
		test.Error("the first character, even of an empty text, should start one")
	}
}

// Carriage return and line feed, which stay together as one line break (UAX #29, GB3).
const (
	carriageReturn = '\r'
	lineFeed       = '\n'
)

// clusterStarts tells, for each character of a text, whether a grapheme cluster starts there, put
// together from this package's rules as a program cutting text does: a control or a line break
// stands alone (GB3 to GB5), a Hangul syllable, a conjunct and a prepended mark stay whole, what
// joins the character before it (a mark, a skin tone, a joiner) does, and regional indicators go
// in pairs.
func clusterStarts(text []rune) []bool {
	starts := make([]bool, len(text))
	for index := range text {
		starts[index] = index == 0 || startsAt(text, index)
	}
	return starts
}

// startsAt tells whether a cluster starts at text[index], after index > 0 characters: StartsCluster,
// with a joiner kept with what comes before it and controls and line breaks alone.
func startsAt(text []rune, index int) bool {
	previous, character := text[index-1], text[index]
	switch {
	case previous == carriageReturn && character == lineFeed:
		return false
	case breaksAlways(previous) || breaksAlways(character):
		return true
	case character == ZeroWidthJoiner:
		return false
	}
	return StartsCluster(text, index)
}

// clustersOf cuts a text into its grapheme clusters.
func clustersOf(text []rune) [][]rune {
	var clusters [][]rune
	for index, starts := range clusterStarts(text) {
		if starts {
			clusters = append(clusters, nil)
		}
		clusters[len(clusters)-1] = append(clusters[len(clusters)-1], text[index])
	}
	return clusters
}

// FuzzAnyTextCutsIntoWholeClusters cuts any text into grapheme clusters by this package's rules,
// as a line too long for its box is cut: the clusters are never empty and join back into the
// text; no cluster but the first starts with what belongs to the character before it (a combining
// mark, by Unicode's own tables, or a skin tone); no cluster holds more than one flag; and where a text is cut
// depends only on what comes before, so a cut found while a line is read is never taken back.
func FuzzAnyTextCutsIntoWholeClusters(f *testing.F) {
	for _, seed := range []string{"é", "🇪🇸🇫🇷🇩", "👍🏽‍🔥", "प्र", "क्‍ष", "각각", "؀١", "\r\ń", "abc"} {
		f.Add(seed)
	}
	f.Fuzz(func(test *testing.T, written string) {
		text := []rune(written)
		clusters := clustersOf(text)
		var joined []rune
		for number, cluster := range clusters {
			if len(cluster) == 0 {
				test.Fatalf("cluster %d of %q is empty", number, written)
			}
			checkClusterStart(test, text, len(joined), number)
			joined = append(joined, cluster...)
			checkFlagsWhole(test, cluster)
		}
		if string(joined) != string(text) {
			test.Fatalf("the clusters of %q join into %q", written, string(joined))
		}
		checkCutsLookBackOnly(test, text)
	})
}

// checkClusterStart checks that cluster number, starting at text[start], starts with a character
// of its own: after the first, not a combining mark or a skin tone, unless a control or a line
// break comes before it, which no cluster takes in.
func checkClusterStart(test *testing.T, text []rune, start, number int) {
	test.Helper()
	character := text[start]
	if number == 0 || breaksAlways(text[start-1]) {
		return
	}
	if unicode.In(character, unicode.Mn, unicode.Me) || isSkinTone(character) {
		test.Fatalf("a cluster of %q starts with %U, which belongs to the character before it", string(text), character)
	}
}

// checkFlagsWhole checks that a cluster holds at most one flag's two regional indicators.
func checkFlagsWhole(test *testing.T, cluster []rune) {
	test.Helper()
	indicators := 0
	for _, character := range cluster {
		if isRegionalIndicator(character) {
			indicators++
		}
	}
	if indicators > 2 {
		test.Fatalf("the cluster %q holds %d regional indicators: more than one flag", string(cluster), indicators)
	}
}

// longestPrefixChecked is how many of a fuzzed text's prefixes are cut again: a conjunct is
// looked for back through every mark before it, so cutting every prefix of a long text of marks
// takes the cube of its length, and the fuzzer would spend its time there.
const longestPrefixChecked = 64

// checkCutsLookBackOnly checks that each prefix of a text, up to longestPrefixChecked characters,
// is cut where the whole text is.
func checkCutsLookBackOnly(test *testing.T, text []rune) {
	test.Helper()
	whole := clusterStarts(text)
	for length := range min(len(text), longestPrefixChecked) {
		if !slices.Equal(clusterStarts(text[:length]), whole[:length]) {
			test.Fatalf("%q is cut elsewhere once %q follows", string(text[:length]), string(text[length:]))
		}
	}
}

// Every character, and a value past the last one, is told as Unicode's own tables tell it: a mark
// is a mark, a spacing mark is never also a combining one, and what is told below a first code
// point without searching a table is what the table says. There are few enough characters to ask
// of each, which no fuzzer would.
func TestTheFastPathsAgreeWithUnicodesTablesForEveryCharacter(test *testing.T) {
	for character := rune(-1); character <= unicode.MaxRune+1; character++ {
		if IsMark(character) != unicode.In(character, unicode.Mn, unicode.Me) {
			test.Errorf("IsMark(%U) = %v, unlike Unicode's tables", character, IsMark(character))
		}
		if isSpacingMark(character) && (IsMark(character) || !(unicode.Is(unicode.Mc, character) || character == thaiAm || character == laoAm)) {
			test.Errorf("isSpacingMark(%U), which is no spacing mark", character)
		}
		if isRegionalIndicator(character) != unicode.Is(unicode.Regional_Indicator, character) {
			test.Errorf("isRegionalIndicator(%U) = %v, unlike Unicode's tables", character, isRegionalIndicator(character))
		}
		if prependsTo(character, 'a') != unicode.Is(prependedMarks, character) {
			test.Errorf("prependsTo(%U, 'a') = %v, unlike the table of prepended marks", character, prependsTo(character, 'a'))
		}
	}
}

// A spacing mark is a vowel sign drawn beside its letter, which a cut must not take from it, as
// Devanagari's aa or Thai's am; Myanmar's aa is one Unicode lets a text be cut before, and an
// accent drawn over its letter is a mark but no spacing one.
func TestASpacingMarkStaysBesideItsLetter(test *testing.T) {
	const devanagariAa, myanmarTallAa, acute = 0x093E, 0x102B, 0x0301
	for character, isSpacing := range map[rune]bool{devanagariAa: true, thaiAm: true, laoAm: true, myanmarTallAa: false, acute: false, 'a': false} {
		if isSpacingMark(character) != isSpacing {
			test.Errorf("isSpacingMark(%U) = %v", character, !isSpacing)
		}
	}
}

// clusterCut is a text and whether it may be cut before its last character.
type clusterCut struct {
	name string
	text string
	cut  bool
}

// clusterCuts are the places a text may and may not be cut. A character that belongs to the
// cluster before it keeps the cut away, after whatever letter or emoji it follows; a letter after
// a letter starts a cluster of its own. Several came from texts that fitted wrong on Android with
// Noto fonts installed: "प्रकाश" into "प्…", "काका" into "क…", "ทำทำ" into "ท…".
var clusterCuts = []clusterCut{
	{"an accent written apart", "e\u0301", false},
	{"a letter after a letter", "ab", true},
	{"a skin tone", "\U0001F44D\U0001F3FD", false},
	{"the lightest skin tone", "\U0001F44D\U0001F3FB", false},
	{"the darkest skin tone", "\U0001F44D\U0001F3FF", false},
	{"a letter after a joiner", "\U0001F468‍\U0001F469", false},
	// a vowel sign with room of its own (a spacing mark) stays with its consonant
	{"Devanagari's vowel sign aa", "का", false},
	// Thai's sara am and Lao's am are letters (Lo), not marks, but Unicode keeps them as spacing marks
	{"Thai's am", "ทำ", false},
	{"Lao's am", "ກຳ", false},
	// a few spacing marks Unicode lets a text be cut before, as Myanmar's tall aa
	{"Myanmar's tall aa", "ခါ", true},
	// a consonant, a virama and a consonant are one conjunct (UAX #29, GB9c); only a virama joins them
	{"an Indic conjunct", "प्र", false},
	{"two consonants no virama joins", "पर", true},
	{"a word after a conjunct", "प्र र", true},
	// a Hangul syllable written as loose letters (jamo) is one syllable (GB6 to GB8, GraphemeBreakTest.txt)
	{"a leading consonant, then a vowel", "\u1100\u1161", false},
	{"a leading consonant, then a whole syllable", "ᄀ가", false},
	{"an open syllable, then a trailing consonant", "\uac00\u11a8", false},
	{"a closed syllable, then a trailing consonant", "각ᆨ", false},
	{"a leading consonant, then a trailing one", "ᄀᆨ", true},
	{"a closed syllable, then a vowel", "각ᅡ", true},
	{"two syllables", "가가", true},
	// a prepended mark, as the Arabic number sign, is written under the digits after it (GB9b)
	{"the Arabic number sign, then a digit", "؀١", false},
	{"the Arabic number sign, then a line break", "؀\n", true},
}

// A text is cut only between grapheme clusters, as Unicode tells them (UAX #29): cutting inside
// one leaves half a letter, a syllable or an emoji, and changes the word.
func TestATextIsCutOnlyBetweenGraphemeClusters(test *testing.T) {
	for _, each := range clusterCuts {
		characters := []rune(each.text)
		last := len(characters) - 1
		if got := StartsCluster(characters, last); got != each.cut {
			test.Errorf("%s: a cut before %U is allowed %v, want %v", each.name, characters[last], got, each.cut)
		}
	}
}
