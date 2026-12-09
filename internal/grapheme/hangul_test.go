package grapheme

import "testing"

// The jamo Unicode writes a syllable apart as (its Hangul Syllable Decomposition, chapter 3.12):
// each syllable's leading consonant, vowel and trailing consonant are counted from these.
const (
	firstLeadingJamo     = 0x1100
	firstVowelJamo       = 0x1161
	beforeFirstTrailing  = 0x11A7 // a syllable's trailing consonant 0 is none
	vowelsTimesTrailings = 21 * hangulSyllablesBlock
	hangulSyllables      = lastHangulSyllable - firstHangulSyllable + 1
)

// jamoOf writes a Hangul syllable apart as its jamo: a leading consonant, a vowel, and a trailing
// consonant when the syllable is closed.
func jamoOf(syllable rune) []rune {
	number := syllable - firstHangulSyllable
	jamo := []rune{firstLeadingJamo + number/vowelsTimesTrailings, firstVowelJamo + number%vowelsTimesTrailings/hangulSyllablesBlock}
	if trailing := number % hangulSyllablesBlock; trailing != 0 {
		jamo = append(jamo, beforeFirstTrailing+trailing)
	}
	return jamo
}

// Every Hangul syllable, written whole or apart as the jamo an input method types, is one
// cluster: each jamo joins the one before it, and a syllable takes a trailing consonant after it,
// a vowel only while it is open, and never a leading consonant, which starts the next syllable.
func TestEverySyllableWrittenAsItsJamoIsOneCluster(test *testing.T) {
	for syllable := rune(firstHangulSyllable); syllable <= lastHangulSyllable; syllable++ {
		jamo := jamoOf(syllable)
		for index := 1; index < len(jamo); index++ {
			if !HangulJoins(jamo[index-1], jamo[index]) {
				test.Fatalf("%c written apart is cut between %U and %U", syllable, jamo[index-1], jamo[index])
			}
		}
		open := len(jamo) == 2
		if !HangulJoins(syllable, beforeFirstTrailing+1) || HangulJoins(syllable, firstVowelJamo) != open {
			test.Fatalf("%c (open: %v) takes the wrong jamo after it", syllable, open)
		}
		if HangulJoins(syllable, firstLeadingJamo) || HangulJoins(syllable, syllable) {
			test.Fatalf("%c joins the syllable after it", syllable)
		}
	}
	if count := lastHangulSyllable - firstHangulSyllable + 1; count != hangulSyllables {
		test.Fatalf("%d syllables, not %d", count, hangulSyllables)
	}
}

// A character that is no Hangul joins no Hangul, before or after it.
func TestOnlyHangulJoinsHangul(test *testing.T) {
	for _, other := range []rune{'a', 0x10FF, 0xD7A4, 0xA97D, 0xD7FC} {
		for _, hangul := range []rune{firstLeadingJamo, firstVowelJamo, beforeFirstTrailing + 1, firstHangulSyllable} {
			if HangulJoins(other, hangul) || HangulJoins(hangul, other) {
				test.Errorf("%U joins %U", other, hangul)
			}
		}
	}
}
