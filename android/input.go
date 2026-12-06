//go:build android

package android

/*
#include <android/input.h>
#include <android/keycodes.h>
#include "activity.h"
*/
import "C"

import "github.com/akrck02/go-renderer/input"

// queueReader turns the input queue's events into an input.State: fingers as the pointer, a
// mouse as a mouse, and a hardware keyboard's keys and letters.
type queueReader struct {
	state   *input.State
	pointer input.TouchPointer
	mouse   mouseReader
	pen     penReader
	// penStream is whether the touch stream under way began with a pen: its route is kept until
	// it ends, so a finger left behind when the pen lifts, or a pen left behind when the finger
	// lifts, does not switch path halfway and leave a button held or a touch down
	penStream bool
	scale     float32   // screen pixels per layout pixel
	env       *C.JNIEnv // the drawing thread's, to ask Android what a key types
	touched   bool      // a finger came down since the on-screen keyboard was last asked for
	accents   accentComposer
	// swallowed is a key whose press took a waiting accent back (Backspace), so its release is not
	// passed on either; input.KeyUnknown when none
	swallowed input.Key
}

// letGo lets go of every key, button and finger held when the activity pauses: their releases
// would never arrive, so a camera would keep turning, and the next touch would count as a second
// finger and never become the pointer.
func (reader *queueReader) letGo() {
	reader.state.Feed().ReleaseEverything()
	reader.pointer.Cancel(reader.state)
	reader.mouse, reader.pen = mouseReader{}, penReader{}
}

// readQueue takes every waiting event from the queue, and tells whether any reached the program.
func (reader *queueReader) readQueue(queue *C.AInputQueue) bool {
	if queue == nil {
		return false
	}
	any := false
	var event *C.AInputEvent
	for C.AInputQueue_getEvent(queue, &event) >= 0 {
		if C.AInputQueue_preDispatchEvent(queue, event) != 0 {
			continue // the on-screen keyboard took it
		}
		handled := reader.handle(event)
		any = any || handled
		C.AInputQueue_finishEvent(queue, event, boolInt(handled))
	}
	return any
}

func boolInt(value bool) C.int {
	if value {
		return 1
	}
	return 0
}

// handle passes one event on; false leaves it to Android.
func (reader *queueReader) handle(event *C.AInputEvent) bool {
	switch C.AInputEvent_getType(event) {
	case C.AINPUT_EVENT_TYPE_MOTION:
		reader.motion(event)
		return true
	case C.AINPUT_EVENT_TYPE_KEY:
		return reader.key(event)
	}
	return false
}

// motion follows fingers: the first one down is the pointer. A mouse and a pen go their own way.
func (reader *queueReader) motion(event *C.AInputEvent) {
	if C.AInputEvent_getSource(event)&C.AINPUT_SOURCE_MOUSE == C.AINPUT_SOURCE_MOUSE {
		reader.mouseMotion(event)
		return
	}
	// a screen that takes a pen marks its fingers' events with SOURCE_STYLUS too: the pointer's tool
	// tells a pen, when a stream begins; a hover belongs to no stream
	action := C.AMotionEvent_getAction(event)
	kind := action & C.AMOTION_EVENT_ACTION_MASK
	if kind == C.AMOTION_EVENT_ACTION_DOWN {
		reader.penStream = isPenTool(C.AMotionEvent_getToolType(event, 0))
	}
	if inTouchStream(kind) && reader.penStream || !inTouchStream(kind) && isPenTool(C.AMotionEvent_getToolType(event, 0)) {
		reader.penMotion(event, kind)
		return
	}
	index := actionPointer(event)
	finger := pointerFinger(event, index)
	x, y := pointerPosition(event, index)
	switch kind {
	case C.AMOTION_EVENT_ACTION_DOWN, C.AMOTION_EVENT_ACTION_POINTER_DOWN:
		reader.pointer.Begin(reader.state, finger, x, y, reader.scale)
		reader.touched = true
	case C.AMOTION_EVENT_ACTION_UP, C.AMOTION_EVENT_ACTION_POINTER_UP:
		reader.pointer.End(reader.state, finger, x, y, reader.scale)
	case C.AMOTION_EVENT_ACTION_CANCEL:
		reader.pointer.Cancel(reader.state)
	case C.AMOTION_EVENT_ACTION_HOVER_ENTER, C.AMOTION_EVENT_ACTION_HOVER_MOVE, C.AMOTION_EVENT_ACTION_HOVER_EXIT:
		// a finger exploring the screen while a screen reader is on: it reads what is under it, and
		// a double tap then presses it (screenreader.go)
		hoverForReader(kind, x, y)
	case C.AMOTION_EVENT_ACTION_MOVE:
		// a move event carries every finger: the pointer follows its own
		for each := C.size_t(0); each < C.AMotionEvent_getPointerCount(event); each++ {
			x, y := pointerPosition(event, each)
			reader.pointer.Move(reader.state, pointerFinger(event, each), x, y, reader.scale)
		}
	}
}

// mouseMotion follows a mouse, or a touchpad's pointer: where it hovers, its buttons and its wheel.
func (reader *queueReader) mouseMotion(event *C.AInputEvent) {
	kind := C.AMotionEvent_getAction(event) & C.AMOTION_EVENT_ACTION_MASK
	fingerTool := C.AMotionEvent_getToolType(event, 0) == C.AMOTION_EVENT_TOOL_TYPE_FINGER
	if isTouchpadGesture(fingerTool, inTouchStream(kind), int(C.AMotionEvent_getButtonState(event)), reader.mouse.buttons) {
		reader.touchpadGesture(event, kind)
		return
	}
	x, y := pointerPosition(event, 0)
	switch kind {
	case C.AMOTION_EVENT_ACTION_SCROLL:
		reader.mouse.scroll(reader.state, float32(C.AMotionEvent_getAxisValue(event, C.AMOTION_EVENT_AXIS_VSCROLL, 0)),
			float32(C.AMotionEvent_getAxisValue(event, C.AMOTION_EVENT_AXIS_HSCROLL, 0)))
	case C.AMOTION_EVENT_ACTION_HOVER_EXIT:
		reader.mouse.leave(reader.state)
	case C.AMOTION_EVENT_ACTION_CANCEL:
		reader.mouse.cancel(reader.state)
	case C.AMOTION_EVENT_ACTION_DOWN:
		reader.touched = true // a click in a field asks for the on-screen keyboard again, as a finger does
		fallthrough
	default:
		reader.mouse.follow(reader.state, x, y, reader.scale, int(C.AMotionEvent_getButtonState(event)))
	}
}

// inTouchStream tells whether a motion action is a touch's, not a hover, a wheel or a button's.
func inTouchStream(kind C.int32_t) bool {
	switch kind {
	case C.AMOTION_EVENT_ACTION_DOWN, C.AMOTION_EVENT_ACTION_MOVE, C.AMOTION_EVENT_ACTION_UP,
		C.AMOTION_EVENT_ACTION_CANCEL, C.AMOTION_EVENT_ACTION_POINTER_DOWN, C.AMOTION_EVENT_ACTION_POINTER_UP:
		return true
	}
	return false
}

// touchpadGesture follows a touchpad's two-finger swipe, which scrolls, and its pinch, whose two
// fingers are touches.
func (reader *queueReader) touchpadGesture(event *C.AInputEvent, kind C.int32_t) {
	distanceX := axisTotal(event, C.AMOTION_EVENT_AXIS_GESTURE_SCROLL_X_DISTANCE)
	distanceY := axisTotal(event, C.AMOTION_EVENT_AXIS_GESTURE_SCROLL_Y_DISTANCE)
	if kind == C.AMOTION_EVENT_ACTION_DOWN {
		reader.mouse.gestureBegins(reader.state)
	}
	reader.mouse.swipe(reader.state, distanceX, distanceY, reader.scale)
	count := C.AMotionEvent_getPointerCount(event)
	switch {
	case kind == C.AMOTION_EVENT_ACTION_UP || kind == C.AMOTION_EVENT_ACTION_CANCEL:
		reader.mouse.liftGestureFingers(reader.state)
	case kind == C.AMOTION_EVENT_ACTION_POINTER_UP:
		reader.mouse.liftGestureFinger(reader.state, pointerFinger(event, actionPointer(event)))
	case count >= 2: // a swipe's one finger is no touch; a pinch's two are
		for each := C.size_t(0); each < count; each++ {
			x, y := pointerPosition(event, each)
			reader.mouse.putGestureFinger(reader.state, pointerFinger(event, each), x, y, reader.scale)
		}
	}
}

// actionPointer is the index of the pointer an event's action is about: the finger that came down
// or lifted in a POINTER_DOWN or a POINTER_UP, and 0 for the other actions.
func actionPointer(event *C.AInputEvent) C.size_t {
	action := C.AMotionEvent_getAction(event)
	return C.size_t((action & C.AMOTION_EVENT_ACTION_POINTER_INDEX_MASK) >> C.AMOTION_EVENT_ACTION_POINTER_INDEX_SHIFT)
}

// pointerFinger is the id Android gives an event's pointer, which stays the same while it is down,
// whatever its index in later events.
func pointerFinger(event *C.AInputEvent, index C.size_t) int64 {
	return int64(C.AMotionEvent_getPointerId(event, index))
}

// pointerPosition is where an event's pointer is, in screen pixels.
func pointerPosition(event *C.AInputEvent, index C.size_t) (x, y float32) {
	return float32(C.AMotionEvent_getX(event, index)), float32(C.AMotionEvent_getY(event, index))
}

// axisTotal adds up an axis of an event's first pointer over the event and every event Android
// batched into it (its history), for an axis that tells a distance moved since the last one.
func axisTotal(event *C.AInputEvent, axis C.int32_t) float32 {
	var total float32
	for each := C.size_t(0); each < C.AMotionEvent_getHistorySize(event); each++ {
		total += float32(C.AMotionEvent_getHistoricalAxisValue(event, axis, 0, each))
	}
	return total + float32(C.AMotionEvent_getAxisValue(event, axis, 0))
}

// isPenTool tells whether a pointer's tool is a pen's: its tip or its eraser.
func isPenTool(tool C.int32_t) bool {
	return tool == C.AMOTION_EVENT_TOOL_TYPE_STYLUS || tool == C.AMOTION_EVENT_TOOL_TYPE_ERASER
}

// penPointer is the index of the pen among an event's pointers, and false when only fingers are
// left (a hand resting on the screen after the pen lifted).
func penPointer(event *C.AInputEvent) (C.size_t, bool) {
	for each := C.size_t(0); each < C.AMotionEvent_getPointerCount(event); each++ {
		if isPenTool(C.AMotionEvent_getToolType(event, each)) {
			return each, true
		}
	}
	return 0, false
}

// penMotion follows a stylus: where it hovers or touches, and which button its touch presses. A
// finger on the screen with it is left out: the pen alone is the pointer.
func (reader *queueReader) penMotion(event *C.AInputEvent, kind C.int32_t) {
	index, found := penPointer(event)
	if kind == C.AMOTION_EVENT_ACTION_CANCEL {
		reader.pen.cancel(reader.state)
		return
	}
	if kind == C.AMOTION_EVENT_ACTION_HOVER_EXIT {
		reader.pen.leave(reader.state)
		return
	}
	if !found {
		return // only fingers are left on the screen: the pen lifted already
	}
	x, y := pointerPosition(event, index)
	buttons := int(C.AMotionEvent_getButtonState(event))
	switch kind {
	case C.AMOTION_EVENT_ACTION_DOWN:
		reader.touched = true // a pen in a field asks for the on-screen keyboard again, as a finger does
		reader.pen.follow(reader.state, x, y, reader.scale, true, buttons)
	case C.AMOTION_EVENT_ACTION_MOVE:
		reader.pen.follow(reader.state, x, y, reader.scale, true, buttons)
	case C.AMOTION_EVENT_ACTION_POINTER_DOWN:
		if actionPointer(event) == index { // the pen touches again while a finger stays
			reader.touched = true
			reader.pen.follow(reader.state, x, y, reader.scale, true, buttons)
		}
	case C.AMOTION_EVENT_ACTION_POINTER_UP:
		if actionPointer(event) == index { // the pen lifts while a finger stays
			reader.pen.follow(reader.state, x, y, reader.scale, false, buttons)
		}
	case C.AMOTION_EVENT_ACTION_HOVER_ENTER, C.AMOTION_EVENT_ACTION_HOVER_MOVE, C.AMOTION_EVENT_ACTION_UP:
		reader.pen.follow(reader.state, x, y, reader.scale, false, buttons)
	}
}

// key passes a key on, from a hardware keyboard or the on-screen one, with the character it types.
func (reader *queueReader) key(event *C.AInputEvent) bool {
	code := C.AKeyEvent_getKeyCode(event)
	if code == C.AKEYCODE_BACK {
		// the program answers it (a dialog closes); one it leaves unanswered leaves the program
		if C.AKeyEvent_getAction(event) == C.AKEY_EVENT_ACTION_DOWN && C.AKeyEvent_getRepeatCount(event) == 0 {
			reader.state.Feed().PressBack()
		}
		return true
	}
	action, meta := C.AKeyEvent_getAction(event), C.AKeyEvent_getMetaState(event)
	pressed := action == C.AKEY_EVENT_ACTION_DOWN
	device := C.AInputEvent_getDeviceId(event)
	key, known := keyFromCode(code, meta&C.AMETA_SHIFT_ON != 0)
	key = layoutKey(key, reader.unshiftedCharacter(code, device))
	repeated := C.AKeyEvent_getRepeatCount(event) > 0
	if reader.swallowsBackspace(key, pressed, repeated) {
		return true
	}
	types := false
	// a shortcut types nothing, as on a desktop: Android would give Ctrl+C its letter
	shortcut := isShortcut(meta&C.AMETA_CTRL_ON != 0, meta&C.AMETA_ALT_ON != 0, meta&C.AMETA_META_ON != 0)
	if pressed && !shortcut {
		unicode := reader.characterOf(action, code, meta, device, known)
		types = unicode != 0
		if !repeated || uint32(unicode)&combiningAccent == 0 { // a dead key held waits once
			for _, character := range reader.accents.typed(unicode) {
				reader.state.Feed().AddCharacter(character)
			}
		}
	}
	if key != input.KeyUnknown {
		if pressed && repeated {
			reader.state.Feed().RepeatKey(key)
		} else {
			reader.state.Feed().SetKey(key, pressed)
		}
	}
	return key != input.KeyUnknown || types
}

// swallowsBackspace tells whether a key is a Backspace that takes a waiting accent back, as
// Android's own fields do, or its release: the text field deletes nothing then. Android gives a
// Backspace no character, so the composer cannot see it among the characters typed.
func (reader *queueReader) swallowsBackspace(key input.Key, pressed, repeated bool) bool {
	if !pressed && key == reader.swallowed && key != input.KeyUnknown {
		reader.swallowed = input.KeyUnknown
		return true
	}
	if pressed && !repeated && key == input.KeyBackspace && reader.accents.takeBack() {
		reader.swallowed = key
		return true
	}
	return false
}

// characterOf asks Android what a key types, which knows every layout, as getUnicodeChar tells it:
// a dead key's accent comes with the combiningAccent bit, for accents to put on the next letter.
// What the key code tells is kept when Android cannot be asked or says the key types nothing.
// device is the keyboard's, whose layout Android answers with.
func (reader *queueReader) characterOf(action, code, meta, device C.int32_t, known rune) int32 {
	if reader.env == nil {
		return int32(known)
	}
	unicode := int32(C.key_character(reader.env, C.int(action), C.int(code), C.int(meta), C.int(device)))
	if unicode == 0 {
		return int32(known)
	}
	return unicode
}

// unshiftedCharacter is the character a key writes on its keyboard's layout with no modifier held,
// and 0 when Android cannot be asked: what the desktop names a key by (glfw.GetKeyName). A dead
// key's accent comes with the combiningAccent bit.
func (reader *queueReader) unshiftedCharacter(code, device C.int32_t) rune {
	if reader.env == nil {
		return 0
	}
	return rune(C.key_character(reader.env, C.AKEY_EVENT_ACTION_DOWN, C.int(code), 0, C.int(device)))
}

// keysFromCodes maps the Android key codes that type nothing of their own to input keys, as
// GLFW's key codes and the browser's KeyboardEvent.code do: modifiers, so a hardware keyboard's
// Ctrl+C is a shortcut, the keys that move or command, and punctuation by its US place, which
// layoutKey reads again by what the keyboard's layout writes on it.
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
