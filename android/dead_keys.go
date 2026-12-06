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

// modifierAccents are the modifier letters Android may name a dead key's accent by, with the
// combining accent each stands for (KeyCharacterMap's own table): ˋ for a grave, ˊ for an acute.
var modifierAccents = map[rune]rune{
	0x2cb: 0x300, 0x2ca: 0x301, 0x2c6: 0x302, 0x2dc: 0x303, 0x2c9: 0x304, 0x2d8: 0x306, 0x2d9: 0x307,
	0x2da: 0x30a, 0x2dd: 0x30b, 0x2c7: 0x30c, 0x2db: 0x328,
}

// combiningOf is the combining accent a dead key stands for. Android's getUnicodeChar names it by
// a spacing accent with the combiningAccent bit (´ for an acute, as the emulator's keyboard does
// for Alt+E), though a keyboard's map writes it as the combining one (U+0301); either is taken.
func combiningOf(accent rune) rune {
	if accent >= 0x300 && accent <= 0x36f {
		return accent
	}
	if combining, found := modifierAccents[accent]; found {
		return combining
	}
	for combining, spacing := range spacingAccents {
		if spacing == accent {
			return combining
		}
	}
	return accent // not one Unicode composes with: typed as it comes, after the letter
}

// accentComposer turns what Android says keys type (KeyEvent.getUnicodeChar) into text, keeping
// a dead key's accent until the next character, which it goes on. It is plain Go, without the
// activity, so the rule is tested on any computer.
type accentComposer struct {
	pending rune // the combining accent of the last dead key, or 0
}

// typed is what a key that Android says types unicode adds to the text: nothing for a dead key,
// whose accent waits; for the character after it, what Unicode composes from both, or else the
// spacing accent then the character, or the character then the combining accent, never before
// it, where it would go on the character typed before. Control characters type nothing, but end a
// waiting accent (control).
func (composer *accentComposer) typed(unicode int32) []rune {
	if bits := uint32(unicode); bits&combiningAccent != 0 {
		return composer.deadKey(combiningOf(rune(bits &^ combiningAccent)))
	}
	character := rune(unicode)
	if character < ' ' || character == 0x7f {
		return composer.control(character)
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

// The control characters that end a waiting accent, as Android's own text fields end it.
const (
	backspaceCharacter = 0x08
	deleteCharacter    = 0x7f
	escapeCharacter    = 0x1b
)

// control is what a control character does to a waiting accent. Enter and Tab write it first, so
// it stays before the line break or the tab rather than going on the next line's first letter;
// Backspace, Delete and Escape take it back. Any other (a key that types nothing, as Shift, which
// a capital after the accent needs) leaves it waiting.
func (composer *accentComposer) control(character rune) []rune {
	switch character {
	case '\n', '\r', '\t':
		pending := composer.pending
		composer.pending = 0
		if pending == 0 {
			return nil
		}
		return alone(pending)
	case backspaceCharacter, deleteCharacter, escapeCharacter:
		composer.takeBack()
	}
	return nil
}

// takeBack forgets a waiting accent, and tells whether there was one: a Backspace that takes an
// accent back deletes nothing else.
func (composer *accentComposer) takeBack() bool {
	waiting := composer.pending != 0
	composer.pending = 0
	return waiting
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
