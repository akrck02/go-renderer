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

// Enter and Tab write the waiting accent before themselves; Backspace and Escape take it back, and
// a key that types nothing (Shift, for a capital) leaves it waiting.
func TestAControlKeyEndsAWaitingAccentAsAndroidsFieldsDo(test *testing.T) {
	const enter, tab, backspace, escape, nothing = '\n', '\t', 0x08, 0x1b, 0
	for _, each := range []struct {
		keys []int32
		want string
	}{
		{[]int32{deadKey(0x301), enter, 'e'}, "´e"},
		{[]int32{deadKey(0x301), tab, 'e'}, "´e"},
		{[]int32{deadKey(0x301), backspace, 'e'}, "e"},
		{[]int32{deadKey(0x301), escape, 'e'}, "e"},
		{[]int32{deadKey(0x301), nothing, 'E'}, "É"},
		{[]int32{'a', enter, 'e'}, "ae"},
	} {
		if typed := typedAll(each.keys...); typed != each.want {
			test.Errorf("%U types %q, want %q", each.keys, typed, each.want)
		}
	}
}

// A Backspace that takes a waiting accent back says so, once: the field must not also delete the
// letter before it. With no accent waiting, Backspace is a Backspace.
func TestBackspaceTakesAWaitingAccentBackOnce(test *testing.T) {
	var composer accentComposer
	composer.typed(deadKey(0x301))
	if !composer.takeBack() {
		test.Error("a waiting accent was not taken back")
	}
	if composer.takeBack() {
		test.Error("a second Backspace took back an accent that was gone")
	}
}

// Android names a dead key's accent by a spacing accent (´ for Alt+E on the emulator's keyboard,
// read there) or a modifier letter (ˋ), not by the combining accent its keyboard map writes: each
// still goes on the next letter.
func TestADeadKeyNamedByItsSpacingAccentComposes(test *testing.T) {
	for _, each := range []struct {
		accent rune
		letter int32
		want   string
	}{
		{'´', 'e', "é"},
		{'^', 'o', "ô"},
		{'¨', 'u', "ü"},
		{0x2cb, 'a', "à"},
		{'~', 'n', "ñ"},
	} {
		if typed := typedAll(deadKey(each.accent), each.letter); typed != each.want {
			test.Errorf("a dead key of %U then %c types %q, want %q", each.accent, each.letter, typed, each.want)
		}
	}
	if typed := typedAll(deadKey('´'), '\n'); typed != "´" {
		test.Errorf("a dead key of ´ then Enter types %q, want the accent alone", typed)
	}
}

// On English (US), International, the apostrophe and Shift with it are dead keys, so every
// apostrophe and quote a person types waits for the next key. A letter Unicode has no accented
// form of keeps the accent Android named the key by in front of it, as Android's own fields write
// it (getDeadChar gives nothing, and the waiting apostrophe stays): "don't" and a quoted "Tea" are
// typed with an apostrophe and a quote, not with an acute and a diaeresis.
func TestADeadKeyBeforeALetterItDoesNotGoOnIsTheAccentAndroidNamedIt(test *testing.T) {
	for _, each := range []struct {
		name string
		keys []int32
		want string
	}{
		{"an apostrophe then t", []int32{'n', deadKey('\''), 't'}, "n't"},
		{"Shift and apostrophe then T", []int32{deadKey('"'), 'T'}, "\"T"},
	} {
		if got := typedAll(each.keys...); got != each.want {
			test.Errorf("%s typed %q, want %q", each.name, got, each.want)
		}
	}
}

// Android reports a dead key by the accent KeyCharacterMap's sCombiningToAccent gives its
// combining accent, not by the combining accent itself; these are those reports, as Android 14's
// framework.jar holds them. English (US), International, a layout Android ships, has a dead
// apostrophe ('̍', reported as ') that Android's own fields turn into an acute, and Shift
// with it ('̎', reported as ") into a diaeresis.
func TestEveryDeadKeyAndroidReportsComposesAsAndroidsOwnFields(test *testing.T) {
	for _, each := range []struct {
		name     string
		reported rune
		letter   rune
		want     string
	}{
		{"US International's apostrophe", '\'', 'e', "é"},
		{"US International's Shift and apostrophe", '"', 'u', "ü"},
		{"a hook above (Vietnamese)", 0x2c0, 'a', "ả"},
		{"a dot below (Vietnamese)", '.', 'a', "ạ"},
		{"a horn, which Android reports as an apostrophe too", '\'', 'o', "ó"},
		{"an acute", 0xb4, 'e', "é"},
		{"a macron", 0xaf, 'e', "ē"},
		{"a cedilla", 0xb8, 'c', "ç"},
		{"a diaeresis", 0xa8, 'o', "ö"},
	} {
		if got := typedAll(deadKey(each.reported), int32(each.letter)); got != each.want {
			test.Errorf("%s: dead %U then %q typed %q, want %q", each.name, each.reported, each.letter, got, each.want)
		}
	}
}

// Android's own fields write a dead key's accent alone as the accent Android named the key by
// (getDeadChar): on English (US), International, an apostrophe then a space, or the apostrophe
// twice, is how a person types an apostrophe at all.
func TestADeadKeyAloneIsTheAccentAndroidNamedIt(test *testing.T) {
	for _, each := range []struct {
		name string
		keys []int32
		want string
	}{
		{"an apostrophe then a space", []int32{deadKey('\''), ' '}, "'"},
		{"an apostrophe twice", []int32{deadKey('\''), deadKey('\'')}, "'"},
		{"Shift and apostrophe then Enter", []int32{deadKey('"'), '\n'}, "\""},
		{"an apostrophe then a grave", []int32{deadKey('\''), deadKey('`'), 'a'}, "'à"},
		{"a combining acute then a space", []int32{deadKey(0x301), ' '}, "´"},
	} {
		if got := typedAll(each.keys...); got != each.want {
			test.Errorf("%s typed %q, want %q", each.name, got, each.want)
		}
	}
}

// Android takes more dead-key accents than the grave-to-ogonek run (its sAccentToCombining, here
// androidAccents), and its own text fields compose any of them with NFC (getDeadChar): a dead
// macron below then b is ḇ, a Greek smooth or rough breathing then α is ἀ or ἁ. A layout that
// declares one of those dead keys should type the same letter here.
func TestEveryAccentAndroidTakesComposesAsAndroidsOwnFieldsDo(test *testing.T) {
	for _, each := range []struct {
		name string
		keys []int32
		want string
	}{
		{"a dead macron below then b", []int32{deadKey(0x2cd), 'b'}, "ḇ"},
		{"a dead smooth breathing then alpha", []int32{deadKey(0x1fbd), 'α'}, "ἀ"},
		{"a dead rough breathing then alpha", []int32{deadKey(0x2bd), 'α'}, "ἁ"},
	} {
		if got := typedAll(each.keys...); got != each.want {
			test.Errorf("%s typed %q, want %q", each.name, got, each.want)
		}
	}
}

// Dead keys in a row, however Android names them, and Shift for a capital: each accent but the
// last is typed alone, the same accent twice is typed once, and Shift lets the accent wait.
func TestDeadKeysInARowAndShiftTypeAsAKeyboardDoes(test *testing.T) {
	const shift = 0 // Shift types nothing
	cases := []struct {
		keys []int32
		want string
	}{
		{[]int32{deadKey('´'), shift, 'E'}, "É"},
		{[]int32{deadKey('´'), deadKey('¨'), deadKey(0x302), 'o'}, "´¨ô"},
		{[]int32{deadKey('´'), deadKey(0x301), 'e'}, "´e"},
		{[]int32{deadKey('¨'), shift, deadKey(0x308), shift, 'U'}, "¨U"},
	}
	for _, each := range cases {
		if typed := typedAll(each.keys...); typed != each.want {
			test.Errorf("%x typed %q, want %q", each.keys, typed, each.want)
		}
	}
}

// Each letter here is one Unicode character for a letter and a combining accent the table holds,
// and a language's keyboard writes it with a dead key: Slovak ĺ, ľ, ď, ť; Esperanto ĉ, ŝ; Latvian
// ģ, ņ; Welsh ŵ; Guarani ẽ. Left out, the dead key types the accent alone and then the letter.
func TestADeadKeyComposesEveryLetterUnicodeComposesWithItsAccent(test *testing.T) {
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
