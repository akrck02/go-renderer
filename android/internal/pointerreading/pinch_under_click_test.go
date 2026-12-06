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

// followTouchpad does with an event what mouseMotion does: IsTouchpadGesture decides, a gesture's
// fingers are touches until its UP or CANCEL lifts them, and anything else follows the mouse.
func followTouchpad(state *input.State, mouse *MouseReader, event touchpadEvent) {
	if !IsTouchpadGesture(true, event.action.InTouchStream(), event.buttons, mouse.Buttons()) {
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

// IsTouchpadGesture decides event by event, where Router decides once a stream begins. A pinch
// whose pad is pressed partway (a clickpad pressed under two fingers) turns into a mouse's press:
// its UP then comes with the button just let go, which IsTouchpadGesture reads as a click's end,
// so the pinch's two fingers are never lifted and every later frame sees a pinch held. A stream
// that began as a gesture ends as one.
func TestAPinchWhosePadIsPressedPartwayLiftsItsFingersWhenItEnds(test *testing.T) {
	test.Skip("hunter: IsTouchpadGesture has no memory of the stream, so a pinch pressed partway leaves its two touches down (round 197)")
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
