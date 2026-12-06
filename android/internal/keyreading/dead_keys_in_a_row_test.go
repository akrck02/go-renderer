package keyreading

import "testing"

// Hunter q, round 119: c52 names a dead key's accent by its spacing form too (0x800000b4 for ´),
// and lets a key that types nothing, such as Shift, leave the accent waiting.

// spacingDeadKey is what getUnicodeChar gives for a dead key named by its spacing accent.
func spacingDeadKey(accent rune) int32 { return int32(combiningAccentBit) | int32(accent) }

// Dead keys in a row, however Android names them, and Shift for a capital: each accent but the
// last is typed alone, the same accent twice is typed once, and Shift lets the accent wait.
func TestDeadKeysInARowAndShiftTypeAsAKeyboardDoes(test *testing.T) {
	const shift = 0 // Shift types nothing
	cases := []struct {
		keys []int32
		want string
	}{
		{[]int32{spacingDeadKey('´'), shift, 'E'}, "É"},
		{[]int32{spacingDeadKey('´'), spacingDeadKey('¨'), deadKey(0x302), 'o'}, "´¨ô"},
		{[]int32{spacingDeadKey('´'), deadKey(0x301), 'e'}, "´e"},
		{[]int32{spacingDeadKey('¨'), shift, deadKey(0x308), shift, 'U'}, "¨U"},
	}
	for _, each := range cases {
		if typed := typedAll(each.keys...); typed != each.want {
			test.Errorf("%x typed %q, want %q", each.keys, typed, each.want)
		}
	}
}
