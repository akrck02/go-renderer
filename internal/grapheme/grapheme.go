// Package grapheme tells what Unicode says of a character's place in a grapheme cluster, the
// stretch of text a reader sees as one character: an accent written apart belongs to its letter,
// a skin tone to its emoji, two regional indicators make one flag, and a conjunct or a Hangul
// syllable stays whole. Each rule names its place in UAX #29, Unicode's text segmentation, and the
// data file its table comes from. StartsCluster puts them together to tell where a text may be
// cut; how a program treats what it does not draw (controls, line breaks) is its own choice.
package grapheme

import "unicode"

// firstCombiningMark is the lowest code point of a combining mark (U+0300, the combining grave
// accent): every character before it, which is most of what an interface writes, is told without
// searching Unicode's tables.
const firstCombiningMark = 0x0300

// IsMark tells a combining mark, which joins the letter before it (an accent written apart).
func IsMark(character rune) bool {
	return character >= firstCombiningMark && unicode.In(character, unicode.Mn, unicode.Me)
}

// isSpacingMark tells a mark that takes room of its own beside its letter, as Devanagari's vowel
// sign ा after क in «का»: it is drawn as a letter, but cutting before it changes the word. It is
// Unicode's Grapheme_Cluster_Break=SpacingMark (UAX #29): the spacing marks (Mc) but
// cuttableSpacingMarks, and Thai's and Lao's am, which are letters (Lo).
func isSpacingMark(character rune) bool {
	if character < firstCombiningMark {
		return false
	}
	if character == thaiAm || character == laoAm {
		return true
	}
	return unicode.Is(unicode.Mc, character) && !unicode.Is(cuttableSpacingMarks, character)
}

// Thai's sara am (ำ) and Lao's am (ຳ), vowels written after their consonant.
const (
	thaiAm = 0x0E33
	laoAm  = 0x0EB3
)

// cuttableSpacingMarks are the spacing marks Unicode lets a text be cut before (UAX #29, checked
// against GraphemeBreakProperty.txt 15.0): Myanmar's and a few other scripts' vowels and tone
// marks that it does not count in the letter's cluster.
var cuttableSpacingMarks = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0x102B, Hi: 0x102C, Stride: 1}, {Lo: 0x1038, Hi: 0x1038, Stride: 1},
		{Lo: 0x1062, Hi: 0x1064, Stride: 1}, {Lo: 0x1067, Hi: 0x106D, Stride: 1},
		{Lo: 0x1083, Hi: 0x1083, Stride: 1}, {Lo: 0x1087, Hi: 0x108C, Stride: 1},
		{Lo: 0x108F, Hi: 0x108F, Stride: 1}, {Lo: 0x109A, Hi: 0x109C, Stride: 1},
		{Lo: 0x1A61, Hi: 0x1A61, Stride: 1}, {Lo: 0x1A63, Hi: 0x1A64, Stride: 1},
		{Lo: 0xAA7B, Hi: 0xAA7B, Stride: 1}, {Lo: 0xAA7D, Hi: 0xAA7D, Stride: 1},
	},
	R32: []unicode.Range32{{Lo: 0x11720, Hi: 0x11721, Stride: 1}},
}

// The skin tones, which change the emoji before them.
const (
	firstSkinTone = 0x1F3FB
	lastSkinTone  = 0x1F3FF
)

// isSkinTone tells a skin tone, which changes the emoji before it (👍🏽).
func isSkinTone(character rune) bool { return character >= firstSkinTone && character <= lastSkinTone }

// ZeroWidthJoiner joins the characters on either side of it: emoji into one (a family, a
// profession), and a consonant to a virama in a conjunct.
const ZeroWidthJoiner = 0x200d

// isRegionalIndicator tells a letter of a flag: two of them name a country.
func isRegionalIndicator(character rune) bool { return character >= 0x1F1E6 && character <= 0x1F1FF }

// StartsCluster tells whether text may be cut before text[index], not inside a grapheme cluster
// (UAX #29): a character joins the one before it when that is a zero-width joiner, when it is a
// mark, a spacing mark or a skin tone, when it ends a conjunct, when the one before is a
// prepended mark, and inside a Hangul syllable. A regional indicator joins the one before it when
// it is the second of a flag: an odd one in a row. The first character always starts one; an
// index outside the text starts none.
func StartsCluster(text []rune, index int) bool {
	if index <= 0 || index >= len(text) {
		return index == 0
	}
	character, previous := text[index], text[index-1]
	if previous == ZeroWidthJoiner || IsMark(character) || isSpacingMark(character) || isSkinTone(character) ||
		endsConjunct(text, index) || prependsTo(previous, character) || hangulJoins(previous, character) {
		return false
	}
	return !isRegionalIndicator(character) || regionalRunBefore(text, index)%2 == 0
}

// regionalRunBefore is how many regional indicators come in a row right before text[index].
func regionalRunBefore(text []rune, index int) int {
	run := 0
	for before := index - 1; before >= 0 && isRegionalIndicator(text[before]); before-- {
		run++
	}
	return run
}
