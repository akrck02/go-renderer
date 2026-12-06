package android

import (
	"slices"
	"unicode/utf8"
)

// combiningAccent is Android's KeyCharacterMap.COMBINING_ACCENT: the bit getUnicodeChar sets on
// what a dead key types, the combining accent it puts on the next letter. As a 32-bit integer
// the value is then negative.
const combiningAccent = 1 << 31

// accent is one combining accent a dead key may type: the letters it goes on and what each
// becomes, in the same order, and the character standing for the accent alone.
type accent struct {
	letters, accented string
	alone             rune
}

// accents are the combining accents of the dead keys of European layouts, by their Unicode
// combining character, as Android's KeyCharacterMap reports them.
var accents = map[rune]accent{
	0x300: {"aeiouAEIOU", "àèìòùÀÈÌÒÙ", '`'},
	0x301: {"aeiouyAEIOUYcnszCNSZ", "áéíóúýÁÉÍÓÚÝćńśźĆŃŚŹ", '´'},
	0x302: {"aeiouAEIOU", "âêîôûÂÊÎÔÛ", '^'},
	0x303: {"anoANO", "ãñõÃÑÕ", '~'},
	0x308: {"aeiouyAEIOUY", "äëïöüÿÄËÏÖÜŸ", '¨'},
	0x30a: {"auAU", "åůÅŮ", '˚'},
	0x30c: {"cenrszCENRSZ", "čěňřšžČĚŇŘŠŽ", 'ˇ'},
	0x327: {"cCsS", "çÇşŞ", '¸'},
}

// accentComposer turns what Android says keys type (KeyEvent.getUnicodeChar) into text, keeping
// a dead key's accent until the next character, which it goes on. It is plain Go, without the
// activity, so the rule is tested on any computer.
type accentComposer struct {
	pending rune // the combining accent of the last dead key, or 0
}

// typed is what a key that Android says types unicode adds to the text: nothing for a dead key,
// whose accent waits; the accented letter for the letter after it; or the accent alone, then
// the character, when the two do not combine. A space after an accent, or the same accent
// again, types the accent alone. Control characters (Enter's new line, Tab) type nothing.
func (composer *accentComposer) typed(unicode int32) []rune {
	if bits := uint32(unicode); bits&combiningAccent != 0 {
		return composer.deadKey(rune(bits &^ combiningAccent))
	}
	character := rune(unicode)
	if character < ' ' || character == 0x7f {
		return nil
	}
	pending := composer.pending
	if pending == 0 {
		return []rune{character}
	}
	composer.pending = 0
	if character == ' ' {
		return []rune{alone(pending)}
	}
	if accented, found := combined(pending, character); found {
		return []rune{accented}
	}
	return []rune{alone(pending), character}
}

// deadKey keeps a dead key's accent for the next character. One already waiting is typed alone,
// and the same accent twice types it once, as a keyboard's way to write the accent itself.
func (composer *accentComposer) deadKey(next rune) []rune {
	pending := composer.pending
	composer.pending = next
	if pending == 0 {
		return nil
	}
	if pending == next {
		composer.pending = 0
	}
	return []rune{alone(pending)}
}

// combined is a letter with a combining accent on it, when Unicode has one character for both.
func combined(accentMark, letter rune) (rune, bool) {
	table, known := accents[accentMark]
	if !known {
		return 0, false
	}
	index := slices.Index([]rune(table.letters), letter)
	if index < 0 {
		return 0, false
	}
	return []rune(table.accented)[index], true
}

// alone is the character that stands for an accent on nothing: the spacing accent, or the
// combining one itself, which shows on nothing, for an accent the table does not know.
func alone(accentMark rune) rune {
	if table, known := accents[accentMark]; known {
		return table.alone
	}
	if !utf8.ValidRune(accentMark) {
		return utf8.RuneError
	}
	return accentMark
}
