package keyreading

import "testing"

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
