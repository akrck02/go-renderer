//go:build js && wasm

package browser

import (
	"unicode/utf8"

	"github.com/akrck02/go-renderer/input"
)

// keysFromCodes maps KeyboardEvent.code (the key's place on the keyboard, whatever its layout
// prints on it) to input keys, as GLFW's key codes do on the desktop.
var keysFromCodes = map[string]input.Key{
	"ArrowUp": input.KeyUp, "ArrowDown": input.KeyDown, "ArrowLeft": input.KeyLeft, "ArrowRight": input.KeyRight,
	"Space": input.KeySpace, "Tab": input.KeyTab, "Enter": input.KeyEnter, "NumpadEnter": input.KeyEnter,
	"Escape":    input.KeyEscape,
	"ShiftLeft": input.KeyShift, "ShiftRight": input.KeyShift,
	"ControlLeft": input.KeyControl, "ControlRight": input.KeyControl,
	"AltLeft": input.KeyAlt, "AltRight": input.KeyAlt,
	"MetaLeft": input.KeySuper, "MetaRight": input.KeySuper,
	"Equal": input.KeyPlus, "NumpadAdd": input.KeyPlus, "Minus": input.KeyMinus, "NumpadSubtract": input.KeyMinus,
	"PageUp": input.KeyPageUp, "PageDown": input.KeyPageDown,
	"BracketLeft": input.KeyLeftBracket, "BracketRight": input.KeyRightBracket,
	"Comma": input.KeyComma, "Period": input.KeyPeriod,
	"Backspace": input.KeyBackspace, "Delete": input.KeyDelete,
	"Home": input.KeyHome, "End": input.KeyEnd,
}

func init() {
	letters := []input.Key{input.KeyA, input.KeyB, input.KeyC, input.KeyD, input.KeyE, input.KeyF, input.KeyG,
		input.KeyH, input.KeyI, input.KeyJ, input.KeyK, input.KeyL, input.KeyM, input.KeyN, input.KeyO, input.KeyP,
		input.KeyQ, input.KeyR, input.KeyS, input.KeyT, input.KeyU, input.KeyV, input.KeyW, input.KeyX, input.KeyY,
		input.KeyZ}
	for index, key := range letters {
		keysFromCodes["Key"+string(rune('A'+index))] = key
	}
	digits := []input.Key{input.Key0, input.Key1, input.Key2, input.Key3, input.Key4, input.Key5, input.Key6,
		input.Key7, input.Key8, input.Key9}
	for index, key := range digits {
		keysFromCodes["Digit"+string(rune('0'+index))] = key
	}
}

// keysByCharacter are keys known by the character they write on the keyboard's own layout, not by
// where they sit, as the desktop knows them: on a Spanish keyboard + has a key of its own, where
// the US layout has ], and - sits where it has /.
var keysByCharacter = map[string]input.Key{"+": input.KeyPlus, "=": input.KeyPlus, "-": input.KeyMinus}

// placesKnownByCharacter are the places where the US layout writes = and -, which the desktop
// knows only by the character they write (windowloop): the Spanish ¡ and ', the Swiss ' or the
// German ß there are neither KeyPlus nor KeyMinus. The page reads them so too once it knows
// what they write without Shift, from the layout (readLayout) or a press without Shift; a first
// press with Shift, where the browser cannot tell the layout, still reads them by place
// (keysFromCodes), as the desktop once did.
var placesKnownByCharacter = map[string]bool{"Equal": true, "Minus": true}

// shiftedPartners are the characters + and - written without Shift on the keys that, with Shift,
// write the character named, at a place (KeyboardEvent.code, a space, KeyboardEvent.key): what
// the desktop reads such a key as, which a page cannot ask the browser for everywhere
// (navigator.keyboard is Chromium's only). Each pair writes that character with Shift on one
// family of layouts and on no other: Shift with the US ] key writes "}", with the US 6 "^".
var shiftedPartners = map[string]string{
	"BracketLeft *": "+", // Portuguese: + with * above it, where the US layout has [
	"Slash _":       "-", // Spanish, German, Italian, Portuguese, the Nordic layouts: - with _ above it
	// Left out, because another layout writes the same with Shift at that place and something
	// else without it (X11's xkb symbols): BracketRight "*" is the Spanish, German and Italian +,
	// but the Belgian $; Minus "?" is the Nordic +, but the Swiss ' and the Turkish Q *; Shift+6
	// writes "6" on French (- without Shift) and on Czech (ž). readLayout and an earlier press
	// tell those apart.
}

// unshiftedCharacter is the character a key writes without Shift, from the character it writes
// with Shift at its place, when shiftedPartners know it.
func unshiftedCharacter(code, shiftedKey string) (string, bool) {
	character, found := shiftedPartners[code+" "+shiftedKey]
	return character, found
}

// keyOf is the input key a key event stands for: by the character it writes (KeyboardEvent.key)
// when that is one of keysByCharacter, or else by its place (KeyboardEvent.code). With Shift held
// the character is the shifted one ("=" for Shift+0 on a Spanish or German layout), and the
// desktop reads a key by its unshifted one (glfw.GetKeyName), so a shifted key is read by the
// unshifted character shiftedPartners know for it, or else by place; the canvas also remembers
// what a place wrote without Shift, and asks the layout where it can (Canvas.readKey).
func keyOf(code, key string, shifted bool) (input.Key, bool) {
	if mapped, found := keysByCharacter[key]; found && !shifted {
		return mapped, true
	}
	if character, found := unshiftedCharacter(code, key); found && shifted {
		return keysByCharacter[character], true
	}
	mapped, known := keysFromCodes[code]
	return mapped, known
}

// isShortcut tells whether a key press with these modifiers is a shortcut rather than typing.
// Control and Alt together are AltGr, as browsers on Windows report it, which types "@", "€" and
// the brackets on many European layouts.
func isShortcut(control, alt, meta bool) bool {
	return meta || control && !alt
}

// typedCharacter returns the character a key press types: KeyboardEvent.key is the character
// itself for printable keys ("a", "Ñ", "€") and a name for the others ("Enter", "ArrowUp"). A press
// with Control or Command held is a shortcut, not typing.
func typedCharacter(key string, shortcut bool) (rune, bool) {
	if shortcut || utf8.RuneCountInString(key) != 1 {
		return 0, false
	}
	character, _ := utf8.DecodeRuneInString(key)
	return character, character >= ' '
}

// mouseButtonBits are the bits of PointerEvent.buttons (1 main, 2 secondary, 4 middle) for the
// input's buttons.
var mouseButtonBits = [...]struct {
	bit    int
	button input.MouseButton
}{{1, input.MouseLeft}, {2, input.MouseRight}, {4, input.MouseMiddle}}

// wheelLines turns a WheelEvent's delta into lines scrolled, the unit GLFW reports, with up
// positive as there. deltaMode 0 counts pixels (about 100 for a notch of a mouse wheel), 1 lines,
// 2 pages.
func wheelLines(delta float64, deltaMode int) float64 {
	switch deltaMode {
	case 1:
		return -delta
	case 2:
		return -delta * 10
	}
	return -delta / 100
}

// cursorStyles are the CSS cursors for the input's pointer shapes.
var cursorStyles = map[input.CursorShape]string{
	input.CursorArrow:            "default",
	input.CursorText:             "text",
	input.CursorHand:             "pointer",
	input.CursorResizeHorizontal: "ew-resize",
	input.CursorResizeVertical:   "ns-resize",
	input.CursorMove:             "move",
}
