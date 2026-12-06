package grapheme

// hangulPart is what a Hangul character is to a syllable: a loose leading consonant, vowel or
// trailing consonant (jamo, as an old text or an input method writes them apart), or a whole
// syllable, open (ending in its vowel, as 가) or closed (ending in a consonant, as 각).
type hangulPart int

const (
	notHangul hangulPart = iota
	hangulLeading
	hangulVowel
	hangulTrailing
	hangulOpenSyllable
	hangulClosedSyllable
)

// The Hangul syllables (가 to 힣) come in blocks of 28 that share a leading consonant and a vowel:
// the first of each is open, and the other 27 add a trailing consonant.
const (
	firstHangulSyllable  = 0xAC00
	lastHangulSyllable   = 0xD7A3
	hangulSyllablesBlock = 28
)

// hangulPartOf tells what a character is to a Hangul syllable (GraphemeBreakProperty.txt 15.1's L,
// V, T, LV and LVT).
func hangulPartOf(character rune) hangulPart {
	switch {
	case character < 0x1100:
		return notHangul
	case character <= 0x115F, 0xA960 <= character && character <= 0xA97C:
		return hangulLeading
	case character <= 0x11A7, 0xD7B0 <= character && character <= 0xD7C6:
		return hangulVowel
	case character <= 0x11FF, 0xD7CB <= character && character <= 0xD7FB:
		return hangulTrailing
	case firstHangulSyllable <= character && character <= lastHangulSyllable:
		if (character-firstHangulSyllable)%hangulSyllablesBlock == 0 {
			return hangulOpenSyllable
		}
		return hangulClosedSyllable
	}
	return notHangul
}

// HangulJoins tells whether two Hangul characters are one syllable (UAX #29, GB6 to GB8): a
// leading consonant joins a leading consonant, a vowel or a syllable after it, a vowel or an open
// syllable joins a vowel or a trailing consonant, and a trailing consonant or a closed syllable
// joins another trailing consonant.
func HangulJoins(previous, character rune) bool {
	after := hangulPartOf(character)
	switch hangulPartOf(previous) {
	case hangulLeading:
		return after != notHangul && after != hangulTrailing
	case hangulVowel, hangulOpenSyllable:
		return after == hangulVowel || after == hangulTrailing
	case hangulTrailing, hangulClosedSyllable:
		return after == hangulTrailing
	}
	return false
}
