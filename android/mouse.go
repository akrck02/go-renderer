package android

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

// mouseReader follows a mouse, or a touchpad's pointer, as a desktop does: hovering moves the
// cursor, its buttons are the input's own, and its wheel scrolls. A mouse is not a finger: it
// leaves no touch behind, its right button is not a left one, and it hovers without a screen
// reader on (a Chromebook, Samsung DeX, a Bluetooth mouse on a tablet). Android lets one device
// press at a time: a touch from another one cancels the mouse's press (cancel).
type mouseReader struct {
	buttons int // the button bits held at the last event
}

// follow moves the cursor to where the mouse is, in screen pixels (scale screen pixels to a
// layout pixel), and presses and lets go of the buttons whose bits changed. Android tells the
// buttons held in every event, but not always in the event that changed them: a second button
// pressed while one is held arrives as a move.
func (mouse *mouseReader) follow(state *input.State, x, y, scale float32, held int) {
	state.Feed().MoveCursor(float64(x/scale), float64(y/scale))
	for _, each := range mouseButtonBits {
		if held&each.bit != mouse.buttons&each.bit {
			state.Feed().SetButton(each.button, held&each.bit != 0)
		}
	}
	mouse.buttons = held
}

// cancel lets go of every button the mouse holds without a click, when Android cancels its press
// (ACTION_CANCEL): the person did not let go, the system took the mouse away.
func (mouse *mouseReader) cancel(state *input.State) {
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
	mouseReader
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
	pen.mouseReader.follow(state, x, y, scale, pen.contact)
}

// cancel lets go of the pen's button without a click, when Android cancels its touch.
func (pen *penReader) cancel(state *input.State) {
	pen.contact = 0
	pen.mouseReader.cancel(state)
}

// leave marks the mouse gone from the window, when it hovers out of it. Android also ends the
// hover when a button goes down, but the press moves the cursor back at once.
func (mouse *mouseReader) leave(state *input.State) {
	state.Feed().PointerLeaves()
}

// scroll turns the wheel: Android's vertical axis is positive away from the person, as the
// input's is, and its horizontal axis is positive to the right, where the input's is to the left.
func (mouse *mouseReader) scroll(state *input.State, vertical, horizontal float32) {
	state.Feed().AddScroll(float64(vertical))
	state.Feed().AddHorizontalScroll(-float64(horizontal))
}
