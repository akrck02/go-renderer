package pointerreading

import "github.com/akrck02/go-renderer/input"

// Android's mouse button bits, as MotionEvent.getButtonState gives them.
const (
	buttonPrimary   = 1 << 0
	buttonSecondary = 1 << 1
	buttonTertiary  = 1 << 2
)

// mouseButtonBits pairs Android's button bits with the input's mouse buttons.
var mouseButtonBits = []struct {
	bit    int
	button input.MouseButton
}{
	{buttonPrimary, input.MouseLeft},
	{buttonSecondary, input.MouseRight},
	{buttonTertiary, input.MouseMiddle},
}

// MouseReader follows a mouse, or a touchpad's pointer, as a desktop does: hovering moves the
// cursor, its buttons are the input's own, and its wheel scrolls. A mouse is not a finger: it
// leaves no touch behind, its right button is not a left one, and it hovers without a screen
// reader on (a Chromebook, Samsung DeX, a Bluetooth mouse on a tablet). A touchpad is a mouse too,
// whose two-finger swipe scrolls and whose pinch is two touches. Android lets one device
// press at a time: a touch from another one cancels the mouse's press (Cancel).
type MouseReader struct {
	buttons        int    // the button bits held at the last event
	gestureFingers uint64 // the fingers of a touchpad's pinch down as touches, one bit each by id
	inGesture      bool   // the touch stream under way began as a touchpad's gesture (InGesture)
	// where the mouse last was, in layout pixels, for a touchpad's gesture to stay at
	cursorX, cursorY float64
	placed           bool // the mouse has been somewhere
}

// Follow moves the cursor to where the mouse is, in screen pixels (scale screen pixels to a
// layout pixel), and presses and lets go of the buttons whose bits changed. Android tells the
// buttons held in every event, but not always in the event that changed them: a second button
// pressed while one is held arrives as a move.
func (mouse *MouseReader) Follow(state *input.State, x, y, scale float32, held int) {
	mouse.cursorX, mouse.cursorY, mouse.placed = float64(x/scale), float64(y/scale), true
	state.Feed().MoveCursor(mouse.cursorX, mouse.cursorY)
	for _, each := range mouseButtonBits {
		if held&each.bit != mouse.buttons&each.bit {
			state.Feed().SetButton(each.button, held&each.bit != 0)
		}
	}
	mouse.buttons = held
}

// Buttons is Android's button bits the mouse held at its last event.
func (mouse *MouseReader) Buttons() int {
	return mouse.buttons
}

// Cancel lets go of every button the mouse holds without a click, when Android cancels its press
// (ACTION_CANCEL): the person did not let go, the system took the mouse away.
func (mouse *MouseReader) Cancel(state *input.State) {
	for _, each := range mouseButtonBits {
		if mouse.buttons&each.bit != 0 {
			state.Feed().CancelButton(each.button)
		}
	}
	mouse.buttons = 0
}

// Android's button bits for a stylus's side buttons (MotionEvent.BUTTON_STYLUS_PRIMARY).
const buttonStylusPrimary = 1 << 5

// penReader follows a stylus as a precise mouse: hovering above the screen moves the cursor, a
// touch presses the left button, and a touch with the side button held presses the right one, as
// Android's views open a context menu for it. The button is chosen when the pen touches and kept
// until it lifts. A pen leaves no finger in the touches, so it never starts a pinch.
type penReader struct {
	MouseReader
	contact int // the button bit the pen's touch presses, or 0 while it hovers
}

// follow moves the cursor to the pen and presses or lets go of the button its touch presses.
// androidButtons is the event's button state.
func (pen *penReader) follow(state *input.State, x, y, scale float32, touching bool, androidButtons int) {
	switch {
	case !touching:
		pen.contact = 0
	case pen.contact == 0 && androidButtons&buttonStylusPrimary != 0:
		pen.contact = buttonSecondary
	case pen.contact == 0:
		pen.contact = buttonPrimary
	}
	pen.MouseReader.Follow(state, x, y, scale, pen.contact)
}

// cancel lets go of the pen's button without a click, when Android cancels its touch.
func (pen *penReader) cancel(state *input.State) {
	pen.contact = 0
	pen.MouseReader.Cancel(state)
}

// Leave marks the mouse gone from the window, when it hovers out of it. Android also ends the
// hover when a button goes down, but the press moves the cursor back at once.
func (mouse *MouseReader) Leave(state *input.State) {
	state.Feed().PointerLeaves()
}

// pixelsPerScrollLine is how many layout pixels make a line of scroll, the input's unit, as the
// browser counts a wheel's or a touchpad's pixels (wheelLines).
const pixelsPerScrollLine = 100

// touchpadFingerBase numbers a touchpad pinch's fingers apart from the screen's, which Android
// numbers from 0 too.
const touchpadFingerBase = 1 << 32

// isTouchpadGesture tells whether a mouse-source event is a touchpad's gesture: a two-finger
// swipe or a pinch, which Android 13 and later send as fingers (fingerTool) that move with the
// gesture while the cursor stays, pressing nothing. A touchpad's own pointer moves as hovers,
// and its clicks and drags hold a button, so a finger stream with no button held, in the event
// or by the mouse, is a gesture. inTouchStream is whether the action is a touch's (down, move,
// up, cancel, a pointer down or up), not a hover, a wheel or a button's.
func isTouchpadGesture(fingerTool, inTouchStream bool, buttons, mouseButtons int) bool {
	return fingerTool && inTouchStream && buttons == 0 && mouseButtons == 0
}

// InGesture tells whether a mouse-source event belongs to a touchpad's gesture (isTouchpadGesture).
// As Router does for a pen, it decides when a touch stream begins and keeps the answer until the
// stream ends: a clickpad pressed partway under a pinch holds a button in the middle of the
// gesture, and its UP comes with the button just let go, but the stream stays a gesture, so its
// UP or CANCEL lifts the pinch's fingers. A stream's end also takes any finger still down.
// fingerTool is whether the event's first pointer is a finger.
func (mouse *MouseReader) InGesture(fingerTool bool, action Action, buttons int) bool {
	if action == ActionDown {
		mouse.inGesture = isTouchpadGesture(fingerTool, true, buttons, mouse.buttons)
	}
	if !action.InTouchStream() {
		return false
	}
	if action != ActionUp && action != ActionCancel {
		return mouse.inGesture
	}
	ended := mouse.inGesture || mouse.gestureFingers != 0
	mouse.inGesture = false
	return ended
}

// GestureBegins keeps the cursor where the mouse was when a touchpad's gesture begins: Android
// ends the hover first (Leave), and the gesture's fingers are elsewhere, but what a swipe scrolls
// is what is under the cursor.
func (mouse *MouseReader) GestureBegins(state *input.State) {
	if mouse.placed {
		state.Feed().MoveCursor(mouse.cursorX, mouse.cursorY)
	}
}

// Swipe scrolls by a touchpad's two-finger swipe. Android gives the distance to scroll in screen
// pixels, negative when the fingers move down or right, as the content follows them; the input
// scrolls up and left positive, a wheel turned away and tilted left, so the signs turn.
func (mouse *MouseReader) Swipe(state *input.State, distanceX, distanceY, scale float32) {
	state.Feed().AddScroll(-float64(distanceY / scale / pixelsPerScrollLine))
	state.Feed().AddHorizontalScroll(-float64(distanceX / scale / pixelsPerScrollLine))
}

// PutGestureFinger puts down or moves a finger of a touchpad's pinch, as a touch: the two fingers
// make the same pinch as on a touch screen (input.TwoFingers), and press nothing.
func (mouse *MouseReader) PutGestureFinger(state *input.State, finger int64, x, y, scale float32) {
	state.Feed().SetTouch(touchpadFingerBase+finger, float64(x/scale), float64(y/scale))
	mouse.gestureFingers |= 1 << finger
}

// LiftGestureFinger lifts a finger of a touchpad's pinch.
func (mouse *MouseReader) LiftGestureFinger(state *input.State, finger int64) {
	if mouse.gestureFingers&(1<<finger) == 0 {
		return
	}
	state.Feed().LiftTouch(touchpadFingerBase + finger)
	mouse.gestureFingers &^= 1 << finger
}

// LiftGestureFingers lifts every finger of a touchpad's pinch, when the gesture ends.
func (mouse *MouseReader) LiftGestureFingers(state *input.State) {
	for finger := int64(0); mouse.gestureFingers != 0; finger++ {
		mouse.LiftGestureFinger(state, finger)
	}
}

// Scroll turns the wheel: Android's vertical axis is positive away from the person, as the
// input's is, and its horizontal axis is positive to the right, where the input's is to the left.
func (mouse *MouseReader) Scroll(state *input.State, vertical, horizontal float32) {
	state.Feed().AddScroll(float64(vertical))
	state.Feed().AddHorizontalScroll(-float64(horizontal))
}
