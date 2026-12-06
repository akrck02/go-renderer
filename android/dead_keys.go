package android

import "unicode/utf8"

//go:generate go run generate_compositions.go

// combiningAccent is Android's KeyCharacterMap.COMBINING_ACCENT: the bit getUnicodeChar sets on
// what a dead key types, the combining accent it puts on the next letter. As a 32-bit integer
// the value is then negative.
const combiningAccent = 1 << 31

// spacingAccents are the characters that stand for a dead key's accent on nothing, by its
// combining accent, where Unicode has one. An accent with none (a hook above, a dot below) is
// written as its combining accent after a space.
var spacingAccents = map[rune]rune{
	0x300: '`', 0x301: '´', 0x302: '^', 0x303: '~', 0x304: '¯', 0x306: '˘', 0x307: '˙', 0x308: '¨',
	0x30a: '˚', 0x30b: '˝', 0x30c: 'ˇ', 0x327: '¸', 0x328: '˛',
}

// accentComposer turns what Android says keys type (KeyEvent.getUnicodeChar) into text, keeping
// a dead key's accent until the next character, which it goes on. It is plain Go, without the
// activity, so the rule is tested on any computer.
type accentComposer struct {
	pending rune // the combining accent of the last dead key, or 0
}

// typed is what a key that Android says types unicode adds to the text: nothing for a dead key,
// whose accent waits; for the character after it, the one character Unicode composes from both
// (compositions), or else the accent alone and then the character, or, for an accent with no
// spacing form, the character with the combining accent after it. Never is a combining accent
// typed before the character, where it would go on the one typed before. A space after an
// accent, or the same accent again, types the accent alone. Control characters (Enter's new
// line, Tab) type nothing.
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
		return alone(pending)
	}
	if accented, found := compositions[[2]rune{character, pending}]; found {
		return []rune{accented}
	}
	if spacing, found := spacingAccents[pending]; found {
		return []rune{spacing, character}
	}
	return []rune{character, validAccent(pending)}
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
	return alone(pending)
}

// alone is what stands for an accent on nothing: its spacing form, or else the combining accent
// on a space, as Unicode writes an accent alone.
func alone(accentMark rune) []rune {
	if spacing, found := spacingAccents[accentMark]; found {
		return []rune{spacing}
	}
	return []rune{' ', validAccent(accentMark)}
}

// validAccent is an accent, or the replacement character for a value Android gave that is not
// one Unicode can hold.
func validAccent(accentMark rune) rune {
	if !utf8.ValidRune(accentMark) {
		return utf8.RuneError
	}
	return accentMark
}
