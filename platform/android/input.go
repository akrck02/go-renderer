//go:build android

package android

/*
#include <android/input.h>
#include <android/keycodes.h>
#include "activity.h"

// next_event takes the queue's next waiting event, or answers NULL when none waits. Go asks for it
// through this rather than with the address of a Go variable, which cgo would move to the heap at
// every frame's reading.
static AInputEvent *next_event(AInputQueue *queue) {
	AInputEvent *event = NULL;
	if (AInputQueue_getEvent(queue, &event) < 0) {
		return NULL;
	}
	return event;
}
*/
import "C"

import (
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/platform/android/internal/keyreading"
	"github.com/akrck02/go-renderer/platform/android/internal/pointerreading"
)

// queueReader turns the input queue's events into an input.State: fingers and a pen as the
// touch router follows them, a mouse as a mouse, and a hardware keyboard's keys and letters.
type queueReader struct {
	state           *input.State
	touches         pointerreading.Router
	points          []pointerreading.Point // a motion event's pointers, read again into the same room each time
	mouse           pointerreading.MouseReader
	scale           float32   // screen pixels per layout pixel
	javaEnvironment *C.JNIEnv // the drawing thread's, to ask Android what a key types
	touched         bool      // a finger came down since the on-screen keyboard was last asked for
	keys            keyreading.Reader
}

// letGo lets go of every key, button and finger held when the activity pauses: their releases
// would never arrive, so a camera would keep turning, and the next touch would count as a second
// finger and never become the pointer.
func (reader *queueReader) letGo() {
	reader.state.Feed().ReleaseEverything()
	reader.touches.LetGo(reader.state)
	reader.mouse = pointerreading.MouseReader{}
}

// readQueue takes every waiting event from the queue, and tells whether any reached the program.
func (reader *queueReader) readQueue(queue *C.AInputQueue) bool {
	if queue == nil {
		return false
	}
	any := false
	for event := C.next_event(queue); event != nil; event = C.next_event(queue) {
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

// motion follows a touch screen's fingers and pen (pointerreading.Router); a mouse goes its own way.
func (reader *queueReader) motion(event *C.AInputEvent) {
	if C.AInputEvent_getSource(event)&C.AINPUT_SOURCE_MOUSE == C.AINPUT_SOURCE_MOUSE {
		reader.mouseMotion(event)
		return
	}
	read := reader.readMotion(event)
	cameDown, explored := reader.touches.Follow(reader.state, read, reader.scale)
	reader.touched = reader.touched || cameDown
	if explored {
		// a finger exploring the screen while a screen reader is on: it reads what is under it, and
		// a double tap then presses it (screenreader.go)
		point := read.Pointers[read.ActionPointer]
		hoverForReader(C.AMotionEvent_getAction(event)&C.AMOTION_EVENT_ACTION_MASK, point.X, point.Y)
	}
}

// readMotion reads a motion event into plain Go, its pointers into the reader's own room.
func (reader *queueReader) readMotion(event *C.AInputEvent) pointerreading.Motion {
	reader.points = reader.points[:0]
	for each := C.size_t(0); each < C.AMotionEvent_getPointerCount(event); each++ {
		x, y := pointerPosition(event, each)
		reader.points = append(reader.points, pointerreading.Point{Finger: pointerFinger(event, each), X: x, Y: y,
			Pen: isPenTool(C.AMotionEvent_getToolType(event, each))})
	}
	return pointerreading.Motion{
		Action:        actionOf(C.AMotionEvent_getAction(event) & C.AMOTION_EVENT_ACTION_MASK),
		ActionPointer: int(actionPointer(event)),
		Pointers:      reader.points,
		Buttons:       int(C.AMotionEvent_getButtonState(event)),
	}
}

// actionOf names an Android motion action (AMOTION_EVENT_ACTION_*, masked) in plain Go.
func actionOf(kind C.int32_t) pointerreading.Action {
	switch kind {
	case C.AMOTION_EVENT_ACTION_DOWN:
		return pointerreading.ActionDown
	case C.AMOTION_EVENT_ACTION_MOVE:
		return pointerreading.ActionMove
	case C.AMOTION_EVENT_ACTION_UP:
		return pointerreading.ActionUp
	case C.AMOTION_EVENT_ACTION_CANCEL:
		return pointerreading.ActionCancel
	case C.AMOTION_EVENT_ACTION_POINTER_DOWN:
		return pointerreading.ActionPointerDown
	case C.AMOTION_EVENT_ACTION_POINTER_UP:
		return pointerreading.ActionPointerUp
	case C.AMOTION_EVENT_ACTION_HOVER_ENTER:
		return pointerreading.ActionHoverEnter
	case C.AMOTION_EVENT_ACTION_HOVER_MOVE:
		return pointerreading.ActionHoverMove
	case C.AMOTION_EVENT_ACTION_HOVER_EXIT:
		return pointerreading.ActionHoverExit
	case C.AMOTION_EVENT_ACTION_SCROLL:
		return pointerreading.ActionScroll
	}
	return pointerreading.ActionOther
}

// mouseMotion follows a mouse, or a touchpad's pointer: where it hovers, its buttons and its wheel.
func (reader *queueReader) mouseMotion(event *C.AInputEvent) {
	kind := C.AMotionEvent_getAction(event) & C.AMOTION_EVENT_ACTION_MASK
	fingerTool := C.AMotionEvent_getToolType(event, 0) == C.AMOTION_EVENT_TOOL_TYPE_FINGER
	if reader.mouse.InGesture(fingerTool, actionOf(kind), int(C.AMotionEvent_getButtonState(event))) {
		reader.touchpadGesture(event, kind)
		return
	}
	x, y := pointerPosition(event, 0)
	switch kind {
	case C.AMOTION_EVENT_ACTION_SCROLL:
		reader.mouse.Scroll(reader.state, float32(C.AMotionEvent_getAxisValue(event, C.AMOTION_EVENT_AXIS_VSCROLL, 0)),
			float32(C.AMotionEvent_getAxisValue(event, C.AMOTION_EVENT_AXIS_HSCROLL, 0)))
	case C.AMOTION_EVENT_ACTION_HOVER_EXIT:
		reader.mouse.Leave(reader.state)
	case C.AMOTION_EVENT_ACTION_CANCEL:
		reader.mouse.Cancel(reader.state)
	case C.AMOTION_EVENT_ACTION_DOWN:
		reader.touched = true // a click in a field asks for the on-screen keyboard again, as a finger does
		fallthrough
	default:
		reader.mouse.Follow(reader.state, x, y, reader.scale, int(C.AMotionEvent_getButtonState(event)))
	}
}

// touchpadGesture follows a touchpad's two-finger swipe, which scrolls, and its pinch, whose two
// fingers are touches.
func (reader *queueReader) touchpadGesture(event *C.AInputEvent, kind C.int32_t) {
	distanceX := axisTotal(event, C.AMOTION_EVENT_AXIS_GESTURE_SCROLL_X_DISTANCE)
	distanceY := axisTotal(event, C.AMOTION_EVENT_AXIS_GESTURE_SCROLL_Y_DISTANCE)
	if kind == C.AMOTION_EVENT_ACTION_DOWN {
		reader.mouse.GestureBegins(reader.state)
	}
	reader.mouse.Swipe(reader.state, distanceX, distanceY, reader.scale)
	count := C.AMotionEvent_getPointerCount(event)
	switch {
	case kind == C.AMOTION_EVENT_ACTION_UP || kind == C.AMOTION_EVENT_ACTION_CANCEL:
		reader.mouse.LiftGestureFingers(reader.state)
	case kind == C.AMOTION_EVENT_ACTION_POINTER_UP:
		reader.mouse.LiftGestureFinger(reader.state, pointerFinger(event, actionPointer(event)))
	case count >= 2: // a swipe's one finger is no touch; a pinch's two are
		for each := C.size_t(0); each < count; each++ {
			x, y := pointerPosition(event, each)
			reader.mouse.PutGestureFinger(reader.state, pointerFinger(event, each), x, y, reader.scale)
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
