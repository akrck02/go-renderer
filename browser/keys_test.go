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

// A wheel scrolls in the input's lines, its notches, up positive as in GLFW, whatever unit the
// browser counts in: pixels, lines of text (three a notch) or pages (the canvas's height).
func TestTheWheelScrollsInLinesUpPositive(test *testing.T) {
	const pageHeight = 300
	if lines := wheelLines(100, 0, pageHeight); lines != -1 {
		test.Errorf("a notch down in pixels = %v lines, want -1", lines)
	}
	if lines := wheelLines(-3, 1, pageHeight); lines != 1 {
		test.Errorf("a notch up in three lines of text = %v, want 1", lines)
	}
	if lines := wheelLines(-1, 2, pageHeight); lines != 3 {
		test.Errorf("a page up of 300 pixels = %v, want 3", lines)
	}
}

// A key is let go as what it was read as when pressed: on a Spanish keyboard, - pressed and then
// let go with Shift held (which makes it print "_") still lets go of KeyMinus.
func TestAKeyIsReleasedAsItWasPressed(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("Slash", "-", false, false, false))
	canvas.keyReleased(keyEvent("Slash", "_", false, false, false))
	state.Feed().EndFrame()
	if state.Down(input.KeyMinus) {
		test.Error("KeyMinus is still held after its key was let go")
	}
}

// Only the keys pressed while Command was held are let go with it: one pressed before stays held.
func TestLettingGoOfCommandKeepsAKeyPressedBeforeIt(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("KeyW", "w", false, false, false))
	canvas.keyPressed(keyEvent("MetaLeft", "Meta", false, false, true))
	canvas.keyReleased(keyEvent("MetaLeft", "Meta", false, false, false))
	state.Feed().EndFrame()
	if !state.Down(input.KeyW) {
		test.Error("W, pressed before Command, was let go with it")
	}
}
