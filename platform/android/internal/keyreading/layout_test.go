package keyreading

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// A camera zooms with KeyPlus and KeyMinus. On a Spanish keyboard Android names the + key
// RIGHT_BRACKET and the - key SLASH, by their places on a US keyboard (keyboard_layout_spanish.kcm),
// so read by its code alone + would not zoom.
func TestAKeyThatWritesPlusOrMinusIsThatKeyWhereverItSits(test *testing.T) {
	cases := []struct {
		name      string
		placed    input.Key
		unshifted rune
		want      input.Key
	}{
		{"the Spanish + key, named RIGHT_BRACKET", input.KeyRightBracket, '+', input.KeyPlus},
		{"the Spanish - key, named SLASH", input.KeyUnknown, '-', input.KeyMinus},
		{"the French - key, named 6", input.Key6, '-', input.KeyMinus},
		{"the US = key, whose Shift writes +", input.KeyPlus, '=', input.KeyPlus},
		{"the US ] key", input.KeyRightBracket, ']', input.KeyRightBracket},
	}
	for _, each := range cases {
		if got := LayoutKey(each.placed, each.unshifted); got != each.want {
			test.Errorf("%s: got key %d, want %d", each.name, got, each.want)
		}
	}
}

// The Spanish EQUALS key writes ¡, and its < key is given the PLUS key code: neither zooms.
func TestAKeyNamedPlusOrMinusThatWritesSomethingElseIsNeither(test *testing.T) {
	if got := LayoutKey(input.KeyPlus, '¡'); got != input.KeyUnknown {
		test.Errorf("the Spanish ¡ key is key %d, want none", got)
	}
	if got := LayoutKey(input.KeyPlus, '<'); got != input.KeyUnknown {
		test.Errorf("the Spanish < key is key %d, want none", got)
	}
}

// When Android cannot tell what a key writes, its code decides, as before.
func TestAKeyWhoseCharacterIsUnknownIsReadByItsCode(test *testing.T) {
	if got := LayoutKey(input.KeyPlus, 0); got != input.KeyPlus {
		test.Errorf("got key %d, want KeyPlus", got)
	}
}
