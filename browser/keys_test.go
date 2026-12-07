//go:build js && wasm

package browser

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

func TestKeysFollowTheirPlaceOnTheKeyboard(test *testing.T) {
	for code, want := range map[string]input.Key{
		"KeyA": input.KeyA, "KeyZ": input.KeyZ, "Digit0": input.Key0, "Digit9": input.Key9,
		"ArrowLeft": input.KeyLeft, "MetaRight": input.KeySuper, "NumpadEnter": input.KeyEnter,
	} {
		if key, known := keysFromCodes[code]; !known || key != want {
			test.Errorf("%s = %v, %v; want %v", code, key, known, want)
		}
	}
	if _, known := keysFromCodes["F13"]; known {
		test.Error("F13 should be unknown")
	}
}

func TestPrintableKeysTypeTheirCharacter(test *testing.T) {
	for key, want := range map[string]rune{"a": 'a', "Ñ": 'Ñ', "€": '€', " ": ' '} {
		if character, typed := typedCharacter(key, false); !typed || character != want {
			test.Errorf("%q typed %q, %v; want %q", key, character, typed, want)
		}
	}
	for _, key := range []string{"Enter", "ArrowUp", "Backspace", "Shift"} {
		if _, typed := typedCharacter(key, false); typed {
			test.Errorf("%q typed a character", key)
		}
	}
	if _, typed := typedCharacter("c", true); typed {
		test.Error("a shortcut typed a character")
	}
}

// A key that writes + or - without Shift on a known layout is read so the first time it is
// pressed with Shift, from what it writes with Shift at its place; a key that writes some other
// character keeps its place, as does one whose shifted character other layouts share (the Belgian
// $ writes "*" with Shift, as the Spanish + does). The desktop reads a key by the character it
// writes without Shift (glfw.GetKeyName), so only a key read as + zooms in: not Shift+0 on a
// Spanish or German keyboard, which writes "=", nor a question mark on a Swiss or Turkish one.
func TestAShiftedKeyIsReadByWhatItWritesWithoutShift(test *testing.T) {
	cases := []struct {
		name      string
		code, key string
		want      input.Key
	}{
		{"the Spanish - key", "Slash", "_", input.KeyMinus},
		{"the Portuguese + key", "BracketLeft", "*", input.KeyPlus},
		{"the US ] key", "BracketRight", "}", input.KeyRightBracket},
		{"the Belgian $ key", "BracketRight", "*", input.KeyRightBracket},
		{"the Spanish 0 key", "Digit0", "=", input.Key0},
		{"the Swiss ' key", "Minus", "?", input.KeyMinus},
	}
	for _, each := range cases {
		canvas, state := keyboardCanvas(test)
		canvas.keyPressed(keyEvent("ShiftLeft", "Shift", false, false, false))
		canvas.keyPressed(keyEvent(each.code, each.key, false, false, false))
		if !state.Down(each.want) {
			test.Errorf("%s with Shift (%s, %q) does not hold %v", each.name, each.code, each.key, each.want)
		}
		if each.want != input.KeyPlus && state.Down(input.KeyPlus) {
			test.Errorf("%s with Shift (%s, %q) holds KeyPlus", each.name, each.code, each.key)
		}
	}
}
