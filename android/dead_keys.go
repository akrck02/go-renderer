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

// androidAccents is KeyCharacterMap's sAccentToCombining, as Android 14's framework.jar holds it:
// the combining accent each accent Android reports a dead key by stands for. Android reports a
// dead key by a spacing accent, a modifier letter or even plain punctuation (getUnicodeChar
// passes the layout's combining accent through sCombiningToAccent), so English (US),
// International's dead apostrophe ('\u030D') comes as ' and Shift with it ('\u030E') as ". Some
// accents share a report, and Android keeps the last it was given: ' is an acute, though a horn
// and a vertical line above are reported by it too, so a horn types an acute in Android's own
// fields as well.
var androidAccents = map[rune]rune{
	'`': 0x300, 0x2cb: 0x300, '´': 0x301, '\'': 0x301, '^': 0x302, 0x2c6: 0x302, '~': 0x303, 0x2dc: 0x303,
	'¯': 0x304, 0x2d8: 0x306, 0x2d9: 0x307, '¨': 0x308, '"': 0x308, 0x2c0: 0x309, 0x2da: 0x30a,
	0x2dd: 0x30b, 0x2c7: 0x30c, 0x2bb: 0x312, 0x1fbd: 0x313, 0x2bd: 0x314, 0x2bc: 0x315, '.': 0x323,
	'¸': 0x327, 0x2db: 0x328, 0x2cc: 0x329, 0x2cd: 0x331, '-': 0x335,
}

// combiningOf is the combining accent a dead key stands for. Android's getUnicodeChar names it by
// the accent androidAccents lists (´ for an acute, as the emulator's keyboard does for Alt+E),
// though a keyboard's map writes it as the combining one (U+0301); either is taken.
func combiningOf(accent rune) rune {
	if accent >= 0x300 && accent <= 0x36f {
		return accent
	}
	if combining, found := androidAccents[accent]; found {
		return combining
	}
	return accent // not one Unicode composes with: typed as it comes, after the letter
}

// accentComposer turns what Android says keys type (KeyEvent.getUnicodeChar) into text, keeping
// a dead key's accent until the next character, which it goes on. It is plain Go, without the
// activity, so the rule is tested on any computer.
type accentComposer struct {
	pending rune // the combining accent of the last dead key, or 0
	// named is the accent Android named the waiting dead key by, which is what it writes for the
	// accent alone, as Android's own fields do (getDeadChar): English (US), International's
	// apostrophe then a space is an apostrophe. 0 when the key was named by its combining accent.
	named rune
}

// typed is what a key that Android says types unicode adds to the text: nothing for a dead key,
// whose accent waits; for the character after it, what Unicode composes from both, or else the
// accent Android named the key by then the character, as Android's own fields keep it (US
// International's n ' t is "n't"). A dead key named by its combining accent gives the spacing
// accent then the character, or else the character then the combining accent, never before it,
// where it would go on the character typed before. Control characters type nothing, but end a
// waiting accent (control).
func (composer *accentComposer) typed(unicode int32) []rune {
	if bits := uint32(unicode); bits&combiningAccent != 0 {
		accent := rune(bits &^ combiningAccent)
		return composer.deadKey(combiningOf(accent), namedAlone(accent))
	}
	character := rune(unicode)
	if character < ' ' || character == 0x7f {
		return composer.control(character)
	}
	pending := composer.pending
	if pending == 0 {
		return []rune{character}
	}
	if character == ' ' {
		return composer.writeAlone()
	}
	named := composer.named
	composer.pending, composer.named = 0, 0
	if accented, found := compositions[[2]rune{character, pending}]; found {
		return []rune{accented}
	}
	if named != 0 {
		return []rune{named, character}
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
		if composer.pending == 0 {
			return nil
		}
		return composer.writeAlone()
	case backspaceCharacter, deleteCharacter, escapeCharacter:
		composer.takeBack()
	}
	return nil
}

// takeBack forgets a waiting accent, and tells whether there was one: a Backspace that takes an
// accent back deletes nothing else.
func (composer *accentComposer) takeBack() bool {
	waiting := composer.pending != 0
	composer.pending, composer.named = 0, 0
	return waiting
}

// deadKey keeps a dead key's accent for the next character. One already waiting is typed alone,
// and the same accent twice types it once, as a keyboard's way to write the accent itself.
// named is what Android named the new dead key by, for namedAlone.
func (composer *accentComposer) deadKey(next, named rune) []rune {
	if composer.pending == 0 {
		composer.pending, composer.named = next, named
		return nil
	}
	same := composer.pending == next
	written := composer.writeAlone()
	if !same {
		composer.pending, composer.named = next, named
	}
	return written
}

// writeAlone writes the waiting accent on nothing, and forgets it: the accent Android named the
// dead key by, or else what alone gives.
func (composer *accentComposer) writeAlone() []rune {
	pending, named := composer.pending, composer.named
	composer.pending, composer.named = 0, 0
	if named != 0 {
		return []rune{named}
	}
	return alone(pending)
}

// namedAlone is the accent a dead key was named by, to write it alone, or 0 for a combining
// accent, which needs alone's spacing form.
func namedAlone(accent rune) rune {
	if accent >= 0x300 && accent <= 0x36f {
		return 0
	}
	return accent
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
