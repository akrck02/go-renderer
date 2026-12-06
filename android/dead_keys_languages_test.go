package android

import "testing"

// Hunter q, round 72: dead keys of the layouts whose letters the accent table leaves out.

// Each letter here is one Unicode character for a letter and a combining accent the table holds,
// and a language's keyboard writes it with a dead key: Slovak ĺ, ľ, ď, ť; Esperanto ĉ, ŝ; Latvian
// ģ, ņ; Welsh ŵ; Guarani ẽ. Left out, the dead key types the accent alone and then the letter.
func TestADeadKeyComposesEveryLetterUnicodeComposesWithItsAccent(test *testing.T) {
	test.Skip("hunter: the accent table leaves out letters Unicode composes (Slovak ĺ ľ ď ť, Esperanto ĉ ŝ, Latvian ģ ņ, Welsh ŵ, Guarani ẽ): they type the accent alone and the bare letter (severity 2, pre-existing; 7d15bfb covers only part)")
	for _, each := range []struct {
		accent, letter rune
		want           string
	}{
		{0x301, 'l', "ĺ"}, {0x30c, 'l', "ľ"}, {0x30c, 'd', "ď"}, {0x30c, 't', "ť"},
		{0x302, 'c', "ĉ"}, {0x302, 's', "ŝ"}, {0x327, 'g', "ģ"}, {0x327, 'n', "ņ"},
		{0x302, 'w', "ŵ"}, {0x303, 'e', "ẽ"},
	} {
		if got := typedAll(deadKey(each.accent), int32(each.letter)); got != each.want {
			test.Errorf("dead %U then %q typed %q, want %q", each.accent, each.letter, got, each.want)
		}
	}
}

// Dead keys of accents the table does not hold at all (Hungarian's double acute, Lithuanian's
// ogonek, Polish's dot above, Romanian's breve, Latvian's macron) must still give the letter its
// accent. They type the combining accent first and the letter after it, so the accent lands on
// whatever was typed before.
func TestADeadKeyOfAnAccentOutsideTheTablePutsItOnTheNextLetter(test *testing.T) {
	test.Skip("hunter: a dead key of an accent outside the table types its combining mark before the letter, so it lands on the character before (Hungarian ő, Polish ż, Lithuanian ą) (severity 2, regression 7d15bfb)")
	for _, each := range []struct {
		accent, letter rune
		want           string
	}{
		{0x30b, 'o', "ő"}, {0x328, 'a', "ą"}, {0x307, 'z', "ż"}, {0x306, 'a', "ă"}, {0x304, 'e', "ē"},
	} {
		if got := typedAll(int32('x'), deadKey(each.accent), int32(each.letter)); got != "x"+each.want {
			test.Errorf("x, dead %U, %q typed %q, want %q", each.accent, each.letter, got, "x"+each.want)
		}
	}
}

// Two different dead keys in a row type the first accent alone, and the second waits for the
// letter: ´ then ¨ then u is "´ü".
func TestASecondDeadKeyOfAnotherAccentTypesTheFirstAlone(test *testing.T) {
	if got := typedAll(deadKey(0x301), deadKey(0x308), int32('u')); got != "´ü" {
		test.Errorf("´, ¨, u typed %q, want \"´ü\"", got)
	}
}
