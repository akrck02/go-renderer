//go:build android

package android

/*
#include <android/input.h>
#include <android/keycodes.h>
#include "activity.h"
*/
import "C"

import (
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/platform/android/internal/keyreading"
)

// key reads a key event, from a hardware keyboard or the on-screen one, and passes it on
// (keyreading.Reader), with the character Android says it types.
func (reader *queueReader) key(event *C.AInputEvent) bool {
	code := C.AKeyEvent_getKeyCode(event)
	action, meta := C.AKeyEvent_getAction(event), C.AKeyEvent_getMetaState(event)
	device := C.AInputEvent_getDeviceId(event)
	press := keyreading.Press{
		Back:     code == C.AKEYCODE_BACK,
		Pressed:  action == C.AKEY_EVENT_ACTION_DOWN,
		Repeated: C.AKeyEvent_getRepeatCount(event) > 0,
		Shortcut: input.IsShortcut(meta&C.AMETA_CTRL_ON != 0, meta&C.AMETA_ALT_ON != 0, meta&C.AMETA_META_ON != 0),
	}
	key, known := keyFromCode(code, meta&C.AMETA_SHIFT_ON != 0)
	if !press.Back {
		press.Key = keyreading.LayoutKey(key, reader.unshiftedCharacter(code, device))
	}
	return reader.keys.Pass(reader.state, press, func() int32 {
		return reader.characterOf(action, code, meta, device, known)
	})
}

// characterOf asks Android what a key types, which knows every layout, as getUnicodeChar tells it:
// a dead key's accent comes with keyreading's combining-accent bit, for accents to put on the next
// letter.
// What the key code tells is kept when Android cannot be asked or says the key types nothing.
// device is the keyboard's, whose layout Android answers with.
func (reader *queueReader) characterOf(action, code, meta, device C.int32_t, known rune) int32 {
	if reader.javaEnvironment == nil {
		return int32(known)
	}
	unicode := int32(C.key_character(reader.javaEnvironment, C.int(action), C.int(code), C.int(meta), C.int(device)))
	if unicode == 0 {
		return int32(known)
	}
	return unicode
}

// unshiftedCharacter is the character a key writes on its keyboard's layout with no modifier held,
// and 0 when Android cannot be asked: what the desktop names a key by (glfw.GetKeyName). A dead
// key's accent comes with keyreading's combining-accent bit.
func (reader *queueReader) unshiftedCharacter(code, device C.int32_t) rune {
	if reader.javaEnvironment == nil {
		return 0
	}
	return rune(C.key_character(reader.javaEnvironment, C.AKEY_EVENT_ACTION_DOWN, C.int(code), 0, C.int(device)))
}

// keysFromCodes maps the Android key codes that type nothing of their own to input keys, as
// GLFW's key codes and the browser's KeyboardEvent.code do: modifiers, so a hardware keyboard's
// Ctrl+C is a shortcut, the keys that move or command, and punctuation by its US place, which
// keyreading.LayoutKey reads again by what the keyboard's layout writes on it.
var keysFromCodes = map[C.int32_t]input.Key{
	C.AKEYCODE_DEL: input.KeyBackspace, C.AKEYCODE_FORWARD_DEL: input.KeyDelete,
	C.AKEYCODE_ENTER: input.KeyEnter, C.AKEYCODE_NUMPAD_ENTER: input.KeyEnter,
	C.AKEYCODE_TAB: input.KeyTab, C.AKEYCODE_ESCAPE: input.KeyEscape,
	C.AKEYCODE_DPAD_UP: input.KeyUp, C.AKEYCODE_DPAD_DOWN: input.KeyDown,
	C.AKEYCODE_DPAD_LEFT: input.KeyLeft, C.AKEYCODE_DPAD_RIGHT: input.KeyRight,
	C.AKEYCODE_MOVE_HOME: input.KeyHome, C.AKEYCODE_MOVE_END: input.KeyEnd,
	C.AKEYCODE_PAGE_UP: input.KeyPageUp, C.AKEYCODE_PAGE_DOWN: input.KeyPageDown,
	C.AKEYCODE_SHIFT_LEFT: input.KeyShift, C.AKEYCODE_SHIFT_RIGHT: input.KeyShift,
	C.AKEYCODE_CTRL_LEFT: input.KeyControl, C.AKEYCODE_CTRL_RIGHT: input.KeyControl,
	C.AKEYCODE_ALT_LEFT: input.KeyAlt, C.AKEYCODE_ALT_RIGHT: input.KeyAlt,
	C.AKEYCODE_META_LEFT: input.KeySuper, C.AKEYCODE_META_RIGHT: input.KeySuper,
	C.AKEYCODE_EQUALS: input.KeyPlus, C.AKEYCODE_PLUS: input.KeyPlus, C.AKEYCODE_NUMPAD_ADD: input.KeyPlus,
	C.AKEYCODE_MINUS: input.KeyMinus, C.AKEYCODE_NUMPAD_SUBTRACT: input.KeyMinus,
	C.AKEYCODE_LEFT_BRACKET: input.KeyLeftBracket, C.AKEYCODE_RIGHT_BRACKET: input.KeyRightBracket,
	C.AKEYCODE_COMMA: input.KeyComma, C.AKEYCODE_PERIOD: input.KeyPeriod,
}

// keyFromCode maps an Android key code to an input key and the character it types (letters and
// digits, and a space), with Shift for capitals.
func keyFromCode(code C.int32_t, shift bool) (input.Key, rune) {
	switch {
	case code >= C.AKEYCODE_A && code <= C.AKEYCODE_Z:
		letter := rune('a' + code - C.AKEYCODE_A)
		if shift {
			letter -= 'a' - 'A'
		}
		return input.KeyA + input.Key(code-C.AKEYCODE_A), letter
	case code >= C.AKEYCODE_0 && code <= C.AKEYCODE_9:
		return input.Key0 + input.Key(code-C.AKEYCODE_0), rune('0' + code - C.AKEYCODE_0)
	case code >= C.AKEYCODE_F1 && code <= C.AKEYCODE_F12:
		return input.KeyF1 + input.Key(code-C.AKEYCODE_F1), 0
	case code == C.AKEYCODE_SPACE:
		return input.KeySpace, ' '
	}
	return keysFromCodes[code], 0
}
