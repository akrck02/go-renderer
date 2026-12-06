package pointerreading

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// Android 13 and later send a touchpad's two-finger swipe and pinch as fingers of a mouse-source
// stream, with no button held, while its pointer moves as hovers; seen on the Android 14
// emulator with a touchpad made through uinput.
func TestOnlyAFingerStreamWithNoButtonIsATouchpadGesture(t *testing.T) {
	for _, each := range []struct {
		name                      string
		fingerTool, inTouchStream bool
		buttons, mouseButtons     int
		want                      bool
	}{
		{"a two-finger swipe or a pinch", true, true, 0, 0, true},
		{"the touchpad's pointer hovering", true, false, 0, 0, false},
		{"a click and drag on the touchpad", true, true, buttonPrimary, buttonPrimary, false},
		{"the touch's end after its button was let go", true, true, 0, buttonPrimary, false},
		{"a mouse's drag", false, true, buttonPrimary, buttonPrimary, false},
	} {
		if got := isTouchpadGesture(each.fingerTool, each.inTouchStream, each.buttons, each.mouseButtons); got != each.want {
			t.Errorf("%s: a gesture %v, want %v", each.name, got, each.want)
		}
	}
}

// A swipe scrolls as the content follows the fingers: down scrolls up (a wheel turned away), and
// right scrolls left, by the browser's 100 layout pixels to a line. Android's distances are
// negative for fingers moving down or right, in screen pixels.
func TestATwoFingerSwipeScrollsTheWayTheFingersMove(t *testing.T) {
	state, mouse := input.NewState(), MouseReader{}
	fingersDownAndRight := float32(-2 * input.PixelsPerScrollLine * screenScale)
	mouse.Swipe(state, fingersDownAndRight, fingersDownAndRight, screenScale)
	if state.ScrollDelta != 2 || state.ScrollDeltaX != 2 {
		t.Fatalf("a swipe down and right scrolled %v,%v, want 2 lines up and 2 left", state.ScrollDelta, state.ScrollDeltaX)
	}
}

// Android ends the hover before a gesture; the cursor stays where the mouse was, so the swipe
// scrolls what is under it.
func TestTheCursorStaysWhereItWasThroughATouchpadGesture(t *testing.T) {
	state, mouse := input.NewState(), MouseReader{}
	mouse.Follow(state, screenX, screenY, screenScale, 0)
	state.Feed().EndFrame()
	mouse.Leave(state)
	mouse.GestureBegins(state)
	state.Feed().EndFrame()
	if state.CursorX != screenX/screenScale || state.CursorY != screenY/screenScale {
		t.Fatalf("after a gesture began the cursor is at %v,%v, want where the mouse was", state.CursorX, state.CursorY)
	}
}

// A pinch's two fingers are touches, as on a touch screen, so a camera's pinch follows them; they
// press nothing, and they are all lifted when the gesture ends.
func TestATouchpadPinchIsTwoTouchesThatPressNothing(t *testing.T) {
	state, mouse := input.NewState(), MouseReader{}
	mouse.PutGestureFinger(state, 0, 100, 100, screenScale)
	mouse.PutGestureFinger(state, 1, 300, 100, screenScale)
	var fingers input.TwoFingers
	fingers.Step(state)
	mouse.PutGestureFinger(state, 1, 500, 100, screenScale)
	gesture, found := fingers.Step(state)
	if !found || gesture.Spread <= 1 || state.AnyHeld() {
		t.Fatalf("a pinch apart gave %+v (found %v), with a button held %v", gesture, found, state.AnyHeld())
	}
	mouse.LiftGestureFingers(state)
	if len(state.Touches()) != 0 {
		t.Fatalf("%d touches stay after the pinch ended", len(state.Touches()))
	}
}

// A touchpad's click and drag begins with its button held: the stream is the mouse's to its end,
// even when the button is let go before the finger lifts, so no event of it becomes a gesture.
func TestAStreamIsAGestureOrNotFromItsFirstEvent(t *testing.T) {
	mouse := MouseReader{}
	for _, event := range []struct {
		action  Action
		buttons int
	}{
		{ActionDown, buttonPrimary},
		{ActionMove, buttonPrimary},
		{ActionMove, 0},
		{ActionUp, 0},
	} {
		if mouse.InGesture(true, event.action, event.buttons) {
			t.Fatalf("a click's %v with buttons %d was read as a gesture", event.action, event.buttons)
		}
	}
}
