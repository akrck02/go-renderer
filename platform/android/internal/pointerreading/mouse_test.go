package pointerreading

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// A mouse event as Android gives it: where it is, in screen pixels, and the buttons held.
const (
	screenX, screenY = 200, 100
	screenScale      = 2 // screen pixels per layout pixel
)

func TestAMouseHoveringMovesTheCursorWithoutAFinger(t *testing.T) {
	state, mouse := input.NewState(), MouseReader{}
	mouse.Follow(state, screenX, screenY, screenScale, 0)
	if state.CursorX != screenX/screenScale || state.CursorY != screenY/screenScale {
		t.Fatalf("the cursor is at %v,%v, want it where the mouse hovers, in layout pixels", state.CursorX, state.CursorY)
	}
	if len(state.Touches()) != 0 || state.Button(input.MouseLeft) {
		t.Fatal("a mouse that only hovers left a finger on the screen, or a button down")
	}
}

func TestAMouseRightButtonIsTheRightButtonAndLeavesNoFinger(t *testing.T) {
	state, mouse := input.NewState(), MouseReader{}
	mouse.Follow(state, screenX, screenY, screenScale, buttonSecondary)
	if !state.ButtonPressed(input.MouseRight) || state.Button(input.MouseLeft) || len(state.Touches()) != 0 {
		t.Fatal("a right click came as something else than the right button")
	}
	mouse.Follow(state, screenX, screenY, screenScale, 0)
	if !state.Clicked(input.MouseRight) {
		t.Fatal("letting go of the right button where it was pressed is not a right click")
	}
}

// Android tells a button pressed while another is held only in the buttons of a move.
func TestAButtonPressedWhileAnotherIsHeldIsPressedToo(t *testing.T) {
	state, mouse := input.NewState(), MouseReader{}
	mouse.Follow(state, screenX, screenY, screenScale, buttonPrimary)
	mouse.Follow(state, screenX+1, screenY, screenScale, buttonPrimary|buttonTertiary)
	if !state.Button(input.MouseLeft) || !state.Button(input.MouseMiddle) {
		t.Fatal("the middle button pressed while the left one was held is not down")
	}
	mouse.Follow(state, screenX+1, screenY, screenScale, 0) // the system took the mouse away
	if state.AnyHeld() {
		t.Fatal("a button stays held after the mouse let every button go")
	}
}

func TestTheWheelScrollsTheWayADesktopWheelDoes(t *testing.T) {
	state, mouse := input.NewState(), MouseReader{}
	mouse.Scroll(state, 1, 1) // Android: away from the person, and to the right
	if state.ScrollDelta != 1 || state.ScrollDeltaX != -1 {
		t.Fatalf("the wheel scrolled %v,%v, want 1 up and 1 to the right (-1) as on a desktop",
			state.ScrollDelta, state.ScrollDeltaX)
	}
}

// A finger and a mouse used together do not fight over the left button: Android 14 lets one device
// press at a time, so a touch from another device cancels the mouse's press, and its own events
// never reach the program. Cancelled, the press is not a click.
func TestAMousePressAndroidCancelsIsNotAClick(t *testing.T) {
	state, mouse := input.NewState(), MouseReader{}
	mouse.Follow(state, screenX, screenY, screenScale, buttonPrimary)
	mouse.Cancel(state)
	if state.Button(input.MouseLeft) || state.Clicked(input.MouseLeft) {
		t.Fatal("a mouse press Android cancelled is still held, or counts as a click")
	}
	mouse.Follow(state, screenX, screenY, screenScale, 0) // the hover after it
	if state.ButtonReleased(input.MouseLeft) && state.Clicked(input.MouseLeft) {
		t.Fatal("the hover after the cancel made a click")
	}
}

// A pen is read as a mouse, not as a finger: its hover moves the cursor, and its tap is a click.
func TestAPenHoveringMovesTheCursorAndItsTouchIsALeftClick(t *testing.T) {
	state, pen := input.NewState(), penReader{}
	pen.follow(state, screenX, screenY, screenScale, false, 0)
	if state.CursorX != screenX/screenScale || state.AnyHeld() {
		t.Fatal("a pen hovering did not move the cursor, or pressed something")
	}
	pen.follow(state, screenX, screenY, screenScale, true, 0)
	pen.follow(state, screenX, screenY, screenScale, false, 0)
	if !state.Clicked(input.MouseLeft) || len(state.Touches()) != 0 {
		t.Fatal("a pen's tap is not a left click, or left a finger behind")
	}
}

func TestAPenTouchAndroidCancelsIsNotAClick(t *testing.T) {
	state, pen := input.NewState(), penReader{}
	pen.follow(state, screenX, screenY, screenScale, true, 0)
	pen.cancel(state)
	pen.follow(state, screenX, screenY, screenScale, false, 0)
	if state.AnyHeld() || state.Clicked(input.MouseLeft) {
		t.Fatal("a pen touch Android cancelled is still held, or counts as a click")
	}
}

func TestAPenTouchWithItsSideButtonIsARightClickUntilItLifts(t *testing.T) {
	state, pen := input.NewState(), penReader{}
	pen.follow(state, screenX, screenY, screenScale, true, buttonStylusPrimary)
	pen.follow(state, screenX, screenY, screenScale, true, 0) // the side button let go mid-touch
	if !state.Button(input.MouseRight) || state.Button(input.MouseLeft) {
		t.Fatal("a pen touching with its side button held does not hold the right button alone")
	}
	pen.follow(state, screenX, screenY, screenScale, false, 0)
	if !state.Clicked(input.MouseRight) {
		t.Fatal("lifting the pen is not a right click")
	}
}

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

// touchpadEvent is one event of a touchpad's mouse-source stream, as platform/android/input.go's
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

// A pinch whose UP never came (the stream was cut, and a click began) leaves its fingers down as
// touches; the next stream's UP or CANCEL, a click's too, lifts them, so later frames do not see
// a pinch held forever.
func TestAStreamsEndLiftsThePinchFingersStillDown(test *testing.T) {
	for _, end := range []Action{ActionUp, ActionCancel} {
		state, mouse := input.NewState(), MouseReader{}
		pinch := []Point{{Finger: 0, X: 100, Y: 100}, {Finger: 1, X: 300, Y: 100}}
		for _, event := range []touchpadEvent{
			{action: ActionDown, fingers: pinch[:1]},
			{action: ActionPointerDown, fingers: pinch},
			{action: ActionDown, buttons: buttonPrimary},
			{action: end},
		} {
			followTouchpad(state, &mouse, event)
		}
		if touches := len(state.Touches()); touches != 0 {
			test.Errorf("after a click's %v, %d of the cut pinch's touches stay down", end, touches)
		}
	}
}
