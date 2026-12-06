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
// reader on (a Chromebook, Samsung DeX, a Bluetooth mouse on a tablet).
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
