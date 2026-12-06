package pointerreading

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// touchpadEvent is one event of a touchpad's mouse-source stream, as android/input.go's
// mouseMotion reads it: the action, Android's button bits, and the fingers of a pinch.
type touchpadEvent struct {
	action  Action
	buttons int
	fingers []Point
}

// followTouchpad does with an event what mouseMotion does: InGesture decides, a gesture's
// fingers are touches until its UP or CANCEL lifts them, and anything else follows the mouse.
func followTouchpad(state *input.State, mouse *MouseReader, event touchpadEvent) {
	if !mouse.InGesture(true, event.action, event.buttons) {
		mouse.Follow(state, screenX, screenY, screenScale, event.buttons)
		return
	}
	if event.action == ActionUp || event.action == ActionCancel {
		mouse.LiftGestureFingers(state)
		return
	}
	for _, finger := range event.fingers {
		mouse.PutGestureFinger(state, finger.Finger, finger.X, finger.Y, screenScale)
	}
}

// A pinch whose pad is pressed partway (a clickpad pressed under two fingers) holds a button in
// the middle of the gesture, and its UP comes with the button just let go. Read event by event,
// that UP looked like a click's end, so the pinch's two fingers were never lifted and every later
// frame saw a pinch held. A stream that began as a gesture ends as one.
func TestAPinchWhosePadIsPressedPartwayLiftsItsFingersWhenItEnds(test *testing.T) {
	state, mouse := input.NewState(), MouseReader{}
	pinch := []Point{{Finger: 0, X: 100, Y: 100}, {Finger: 1, X: 300, Y: 100}}
	for _, event := range []touchpadEvent{
		{action: ActionDown, fingers: pinch[:1]},
		{action: ActionPointerDown, fingers: pinch},
		{action: ActionMove, buttons: buttonPrimary, fingers: pinch},
		{action: ActionUp},
	} {
		followTouchpad(state, &mouse, event)
	}
	if touches := len(state.Touches()); touches != 0 {
		test.Errorf("%d touches stay down after the pinch ended", touches)
	}
}
