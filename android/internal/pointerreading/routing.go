// Package pointerreading follows Android's pointers as input, in plain Go so its rules are tested on
// any computer: a touch screen's fingers and pen (Router), and a mouse or a touchpad (MouseReader),
// with its wheel, its two-finger swipe and its pinch. The android package reads the motion events
// in cgo and hands each over as a Motion, or calls the reader's methods.
package pointerreading

import "github.com/akrck02/go-renderer/input"

// Action is what a motion event tells, as Android's MotionEvent actions name it
// (ACTION_DOWN, ACTION_POINTER_UP, ACTION_HOVER_MOVE...).
type Action int

// The actions, each named after Android's own.
const (
	// ActionOther is an action the reader has no use for (ACTION_OUTSIDE, the buttons' own...).
	ActionOther Action = iota
	// ActionDown is the first finger or button down (ACTION_DOWN).
	ActionDown
	// ActionMove is pointers that moved while down (ACTION_MOVE).
	ActionMove
	// ActionUp is the last finger or button up (ACTION_UP).
	ActionUp
	// ActionCancel is a gesture the system took away (ACTION_CANCEL).
	ActionCancel
	// ActionPointerDown is another finger down while one already is (ACTION_POINTER_DOWN).
	ActionPointerDown
	// ActionPointerUp is one finger up while another stays (ACTION_POINTER_UP).
	ActionPointerUp
	// ActionHoverEnter is a mouse or stylus that came over the view without touching it
	// (ACTION_HOVER_ENTER).
	ActionHoverEnter
	// ActionHoverMove is a hovering pointer that moved (ACTION_HOVER_MOVE).
	ActionHoverMove
	// ActionHoverExit is a hovering pointer that left the view (ACTION_HOVER_EXIT).
	ActionHoverExit
	// ActionScroll is a wheel or touchpad scroll (ACTION_SCROLL).
	ActionScroll
)

// InTouchStream tells whether an action is a touch's, not a hover, a wheel or a button's: a
// touch stream runs from a DOWN to its UP or CANCEL.
func (action Action) InTouchStream() bool {
	switch action {
	case ActionDown, ActionMove, ActionUp, ActionCancel, ActionPointerDown, ActionPointerUp:
		return true
	}
	return false
}

// IsHover tells a pointer moving above the screen without touching it.
func (action Action) IsHover() bool {
	return action == ActionHoverEnter || action == ActionHoverMove || action == ActionHoverExit
}

// Point is one pointer of a motion event: the id Android gives it, which stays the same while
// it is down, where it is in screen pixels, and whether a pen's tip or eraser makes it.
type Point struct {
	Finger int64
	X, Y   float32
	Pen    bool
}

// Motion is what the drawing thread reads of a touch screen's motion event (the android package's
// readMotion), in plain Go: the rules that follow it are tested on any computer.
type Motion struct {
	Action        Action
	ActionPointer int // the index of the pointer a POINTER_DOWN or POINTER_UP is about
	Pointers      []Point
	Buttons       int // Android's button bits (MotionEvent.getButtonState)
}

// penIndex is the index of the pen among an event's pointers, and false when only fingers are left
// (a hand resting on the screen after the pen lifted).
func (event Motion) penIndex() (int, bool) {
	for index, point := range event.Pointers {
		if point.Pen {
			return index, true
		}
	}
	return 0, false
}

// Router follows a touch screen's events: fingers as the pointer, and a pen as a precise
// mouse (penReader). A screen that takes a pen marks its fingers' events as a stylus's too, so
// the first pointer's tool decides, when a touch stream begins, and the stream keeps that route
// until every pointer lifts: a finger left behind when the pen lifts, or a pen left behind when
// the finger lifts, does not switch path halfway and leave a button held or a touch down. A hover
// belongs to no stream: its own tool decides.
type Router struct {
	pointer   input.TouchPointer
	pen       penReader
	penStream bool // the touch stream under way began with a pen
}

// Follow passes a touch screen's event on. It tells whether a finger or the pen came down, when
// the on-screen keyboard may be asked for again, and whether the event is a finger exploring the
// screen (explored), which the caller hands to the screen reader.
func (router *Router) Follow(state *input.State, event Motion, scale float32) (cameDown, explored bool) {
	firstIsPen := len(event.Pointers) > 0 && event.Pointers[0].Pen
	if event.Action == ActionDown {
		router.penStream = firstIsPen
	}
	if event.Action.InTouchStream() && router.penStream || !event.Action.InTouchStream() && firstIsPen {
		return router.followPen(state, event, scale), false
	}
	if event.Action.IsHover() {
		return false, true
	}
	return router.followFingers(state, event, scale), false
}

// followFingers follows fingers: the first one down is the pointer, and a move event carries every
// finger, each followed. It tells whether a finger came down.
func (router *Router) followFingers(state *input.State, event Motion, scale float32) bool {
	if len(event.Pointers) == 0 {
		return false
	}
	point := event.Pointers[event.ActionPointer]
	switch event.Action {
	case ActionDown, ActionPointerDown:
		router.pointer.Begin(state, point.Finger, point.X, point.Y, scale)
		return true
	case ActionUp, ActionPointerUp:
		router.pointer.End(state, point.Finger, point.X, point.Y, scale)
	case ActionCancel:
		router.pointer.Cancel(state)
	case ActionMove:
		for _, each := range event.Pointers {
			router.pointer.Move(state, each.Finger, each.X, each.Y, scale)
		}
	}
	return false
}

// followPen follows a stylus: where it hovers or touches, and which button its touch presses. A
// finger on the screen with it is left out: the pen alone is the pointer. When the pen touches
// again or lifts while a finger stays, Android tells it with POINTER_DOWN or POINTER_UP, about the
// pen's own index. It tells whether the pen came down.
func (router *Router) followPen(state *input.State, event Motion, scale float32) bool {
	switch event.Action {
	case ActionCancel:
		router.pen.cancel(state)
		return false
	case ActionHoverExit:
		router.pen.Leave(state)
		return false
	}
	index, found := event.penIndex()
	if !found {
		return false // only fingers are left on the screen: the pen lifted already
	}
	point := event.Pointers[index]
	switch event.Action {
	case ActionDown:
		router.pen.follow(state, point.X, point.Y, scale, true, event.Buttons)
		return true
	case ActionPointerDown:
		if event.ActionPointer != index {
			return false // a finger came down beside the pen
		}
		router.pen.follow(state, point.X, point.Y, scale, true, event.Buttons)
		return true
	case ActionMove:
		router.pen.follow(state, point.X, point.Y, scale, true, event.Buttons)
	case ActionPointerUp:
		if event.ActionPointer == index {
			router.pen.follow(state, point.X, point.Y, scale, false, event.Buttons)
		}
	case ActionHoverEnter, ActionHoverMove, ActionUp:
		router.pen.follow(state, point.X, point.Y, scale, false, event.Buttons)
	}
	return false
}

// LetGo lets go of the fingers and the pen, when the activity pauses.
func (router *Router) LetGo(state *input.State) {
	router.pointer.Cancel(state)
	router.pen = penReader{}
}
