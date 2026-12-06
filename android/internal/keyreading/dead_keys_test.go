package keyreading

import (
	"slices"
	"testing"
)

// combiningAccentBit is Android's KeyCharacterMap.COMBINING_ACCENT: the bit getUnicodeChar sets on
// a dead key's accent, which makes the value negative as a 32-bit integer.
const combiningAccentBit = -0x80000000

// deadKey is what getUnicodeChar gives for a dead key of a combining accent.
func deadKey(accent rune) int32 { return int32(combiningAccentBit) | int32(accent) }

// typedAll is the text a run of keys types, each as getUnicodeChar reports it.
func typedAll(keys ...int32) string {
	var composer accentComposer
	var text []rune
	for _, each := range keys {
		text = append(text, composer.typed(each)...)
	}
	return string(text)
}

// On a hardware keyboard with a Spanish or French layout, the accent key types nothing and the
// letter after it types the accented letter: ´ then e is é, as every other system does it.
func TestADeadKeyAndALetterTypeTheAccentedLetter(test *testing.T) {
	for _, each := range []struct {
		accent, letter rune
		want           string
	}{{0x301, 'e', "é"}, {0x300, 'A', "À"}, {0x308, 'u', "ü"}, {0x303, 'n', "ñ"}, {0x302, 'o', "ô"}, {0x327, 'c', "ç"}} {
		if got := typedAll(deadKey(each.accent), each.letter); got != each.want {
			test.Errorf("accent %U then %q typed %q, want %q", each.accent, each.letter, got, each.want)
		}
	}
}

// An accent that does not go on the next character is typed alone, before it, so nothing typed
// is lost; a space after it types the accent alone, as keyboards let one type "´" or "~".
func TestAnAccentThatDoesNotCombineIsTypedAlone(test *testing.T) {
	cases := map[string][]int32{"´x": {deadKey(0x301), 'x'}, "~": {deadKey(0x303), ' '}, "¨": {deadKey(0x308), deadKey(0x308)}}
	for want, keys := range cases {
		if got := typedAll(keys...); got != want {
			test.Errorf("%v typed %q, want %q", keys, got, want)
		}
	}
}

// Keys with no accent pending type what Android says, and control characters type nothing.
func TestPlainKeysTypeTheirCharacter(test *testing.T) {
	if got := []rune(typedAll('a', '\n', 'ß', 0x7f)); !slices.Equal(got, []rune("aß")) {
		test.Errorf("a, a new line, ß and delete typed %q, want \"aß\"", string(got))
	}
}

// An accent with no spacing form that does not compose with the letter goes after it, as a
// combining accent on that letter, never before it, where it would go on the one typed before.
func TestAnAccentWithNoSpacingFormGoesAfterTheLetter(test *testing.T) {
	if got := typedAll('x', deadKey(0x323), 'q'); got != "xq̣" {
		test.Errorf("x, dead dot below, q typed %q, want \"xq\\u0323\"", got)
	}
	if got := typedAll(deadKey(0x323), ' '); got != " ̣" {
		test.Errorf("dead dot below then space typed %q, want the accent on a space", got)
	}
}
