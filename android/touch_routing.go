package android

import "github.com/akrck02/go-renderer/input"

// motionAction is what a motion event tells, as Android's MotionEvent actions name it
// (ACTION_DOWN, ACTION_POINTER_UP, ACTION_HOVER_MOVE...).
type motionAction int

const (
	actionOther motionAction = iota
	actionDown
	actionMove
	actionUp
	actionCancel
	actionPointerDown
	actionPointerUp
	actionHoverEnter
	actionHoverMove
	actionHoverExit
	actionScroll
)

// inTouchStream tells whether an action is a touch's, not a hover, a wheel or a button's: a
// touch stream runs from a DOWN to its UP or CANCEL.
func (action motionAction) inTouchStream() bool {
	switch action {
	case actionDown, actionMove, actionUp, actionCancel, actionPointerDown, actionPointerUp:
		return true
	}
	return false
}

// isHover tells a pointer moving above the screen without touching it.
func (action motionAction) isHover() bool {
	return action == actionHoverEnter || action == actionHoverMove || action == actionHoverExit
}

// touchPoint is one pointer of a motion event: the id Android gives it, which stays the same while
// it is down, where it is in screen pixels, and whether a pen's tip or eraser makes it.
type touchPoint struct {
	finger int64
	x, y   float32
	pen    bool
}

// motionEvent is what the drawing thread reads of a touch screen's motion event (input.go's
// readMotion), in plain Go: the rules that follow it are tested on any computer.
type motionEvent struct {
	action        motionAction
	actionPointer int // the index of the pointer a POINTER_DOWN or POINTER_UP is about
	pointers      []touchPoint
	buttons       int // Android's button bits (MotionEvent.getButtonState)
}

// penIndex is the index of the pen among an event's pointers, and false when only fingers are left
// (a hand resting on the screen after the pen lifted).
func (event motionEvent) penIndex() (int, bool) {
	for index, point := range event.pointers {
		if point.pen {
			return index, true
		}
	}
	return 0, false
}

// touchRouter follows a touch screen's events: fingers as the pointer, and a pen as a precise
// mouse (penReader). A screen that takes a pen marks its fingers' events as a stylus's too, so
// the first pointer's tool decides, when a touch stream begins, and the stream keeps that route
// until every pointer lifts: a finger left behind when the pen lifts, or a pen left behind when
// the finger lifts, does not switch path halfway and leave a button held or a touch down. A hover
// belongs to no stream: its own tool decides.
type touchRouter struct {
	pointer   input.TouchPointer
	pen       penReader
	penStream bool // the touch stream under way began with a pen
}

// follow passes a touch screen's event on. It tells whether a finger or the pen came down, when
// the on-screen keyboard may be asked for again, and whether the event is a finger exploring the
// screen (explored), which the caller hands to the screen reader.
func (router *touchRouter) follow(state *input.State, event motionEvent, scale float32) (cameDown, explored bool) {
	firstIsPen := len(event.pointers) > 0 && event.pointers[0].pen
	if event.action == actionDown {
		router.penStream = firstIsPen
	}
	if event.action.inTouchStream() && router.penStream || !event.action.inTouchStream() && firstIsPen {
		return router.followPen(state, event, scale), false
	}
	if event.action.isHover() {
		return false, true
	}
	return router.followFingers(state, event, scale), false
}

// followFingers follows fingers: the first one down is the pointer, and a move event carries every
// finger, each followed. It tells whether a finger came down.
func (router *touchRouter) followFingers(state *input.State, event motionEvent, scale float32) bool {
	if len(event.pointers) == 0 {
		return false
	}
	point := event.pointers[event.actionPointer]
	switch event.action {
	case actionDown, actionPointerDown:
		router.pointer.Begin(state, point.finger, point.x, point.y, scale)
		return true
	case actionUp, actionPointerUp:
		router.pointer.End(state, point.finger, point.x, point.y, scale)
	case actionCancel:
		router.pointer.Cancel(state)
	case actionMove:
		for _, each := range event.pointers {
			router.pointer.Move(state, each.finger, each.x, each.y, scale)
		}
	}
	return false
}

// followPen follows a stylus: where it hovers or touches, and which button its touch presses. A
// finger on the screen with it is left out: the pen alone is the pointer. When the pen touches
// again or lifts while a finger stays, Android tells it with POINTER_DOWN or POINTER_UP, about the
// pen's own index. It tells whether the pen came down.
func (router *touchRouter) followPen(state *input.State, event motionEvent, scale float32) bool {
	switch event.action {
	case actionCancel:
		router.pen.cancel(state)
		return false
	case actionHoverExit:
		router.pen.leave(state)
		return false
	}
	index, found := event.penIndex()
	if !found {
		return false // only fingers are left on the screen: the pen lifted already
	}
	point := event.pointers[index]
	switch event.action {
	case actionDown:
		router.pen.follow(state, point.x, point.y, scale, true, event.buttons)
		return true
	case actionPointerDown:
		if event.actionPointer != index {
			return false // a finger came down beside the pen
		}
		router.pen.follow(state, point.x, point.y, scale, true, event.buttons)
		return true
	case actionMove:
		router.pen.follow(state, point.x, point.y, scale, true, event.buttons)
	case actionPointerUp:
		if event.actionPointer == index {
			router.pen.follow(state, point.x, point.y, scale, false, event.buttons)
		}
	case actionHoverEnter, actionHoverMove, actionUp:
		router.pen.follow(state, point.x, point.y, scale, false, event.buttons)
	}
	return false
}

// letGo lets go of the fingers and the pen, when the activity pauses.
func (router *touchRouter) letGo(state *input.State) {
	router.pointer.Cancel(state)
	router.pen = penReader{}
}
