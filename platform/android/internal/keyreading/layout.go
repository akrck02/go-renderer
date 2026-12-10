package keyreading

import "github.com/akrck02/go-renderer/input"

// keysByCharacter are keys known by the character they write on the keyboard's layout, not by their
// key code, as the desktop and the browser know them. Android's key codes name the places of a US
// keyboard, and a layout mostly changes only what each place writes: on a Spanish keyboard + is
// the RIGHT_BRACKET key and - the SLASH one, while its EQUALS key writes ¡ and its < key is
// given the PLUS key code.
var keysByCharacter = map[rune]input.Key{'+': input.KeyPlus, '=': input.KeyPlus, '-': input.KeyMinus}

// LayoutKey is the input key a key stands for, from the key its code names (placed) and the
// character it writes on its keyboard's layout with no modifier held (unshifted, 0 when Android
// could not tell). A key that writes +, = or - is KeyPlus or KeyMinus wherever it sits, with Shift
// or Control held too, as the desktop reads a key by its unshifted name. A key whose code names
// KeyPlus or KeyMinus but that writes something else on this layout stands for neither.
func LayoutKey(placed input.Key, unshifted rune) input.Key {
	if key, found := keysByCharacter[unshifted]; found {
		return key
	}
	if unshifted != 0 && (placed == input.KeyPlus || placed == input.KeyMinus) {
		return input.KeyUnknown
	}
	return placed
}
