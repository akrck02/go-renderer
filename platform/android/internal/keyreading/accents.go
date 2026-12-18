package keyreading

import "github.com/akrck02/go-renderer/platform/android/internal/deadkeys"

// combiningAccent is Android's KeyCharacterMap.COMBINING_ACCENT: the bit getUnicodeChar sets on
// what a dead key types, the combining accent it puts on the next letter. As a 32-bit integer
// the value is then negative.
const combiningAccent = 1 << 31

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

// accentComposer turns what Android says keys type (KeyEvent.getUnicodeChar) into text: it reads
// Android's way of telling a dead key, and deadkeys composes. It is plain Go, without the activity,
// so the rule is tested on any computer.
type accentComposer struct {
	composer deadkeys.Composer
}

// typed appends to text what a key that Android says types unicode adds: nothing for a dead key,
// whose accent waits (deadkeys.Composer.DeadKey); for any other, what deadkeys.Composer.Type gives.
func (accents *accentComposer) typed(text []rune, unicode int32) []rune {
	if bits := uint32(unicode); bits&combiningAccent != 0 {
		accent := rune(bits &^ combiningAccent)
		return accents.composer.DeadKey(text, combiningOf(accent), namedAlone(accent))
	}
	return accents.composer.Type(text, rune(unicode))
}

// takeBack forgets a waiting accent, and tells whether there was one (deadkeys.Composer.TakeBack).
func (accents *accentComposer) takeBack() bool { return accents.composer.TakeBack() }

// namedAlone is the accent a dead key was named by, to write it alone, or 0 for a combining
// accent, which deadkeys writes in its spacing form.
func namedAlone(accent rune) rune {
	if accent >= 0x300 && accent <= 0x36f {
		return 0
	}
	return accent
}
