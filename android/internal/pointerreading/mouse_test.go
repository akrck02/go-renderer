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

// Hunter q, round 120, asked whether a finger and a mouse used together fight over the left
// button. Android 14 lets one device press at a time: a touch from another device cancels the
// mouse's press, and its own events never reach the program. Cancelled, the press is not a click.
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

// Hunter q, round 120: a pen went the fingers' way, so its hover moved nothing and its side
// button was not seen.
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
