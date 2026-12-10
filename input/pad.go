package input

import "math"

// A game pad's buttons, in the one layout every pad is read as (an Xbox pad's, as GLFW maps them):
// A is the bottom face button, Y the top one. The backend sets them every frame.

// PadButton is a game pad's button.
type PadButton int

// The buttons of a game pad, in that one layout.
const (
	PadA PadButton = iota
	PadB
	PadX
	PadY
	PadLeftShoulder
	PadRightShoulder
	PadBack
	PadStart
	PadGuide
	PadLeftThumb // pressing the left stick in
	PadRightThumb
	PadUp
	PadRight
	PadDown
	PadLeft
	padButtonCount
)

// padButtons is a game pad's buttons as a State keeps them: which are held, what happened to each
// during this step, and the names the pad prints on them (padlayout.go).
type padButtons struct {
	held   [padButtonCount]bool
	now    [padButtonCount]stepEvents
	layout PadLayout
}

// SetPadButton records a game pad's button as held or let go; going down presses it this frame,
// and going up releases it.
func (feed Feed) SetPadButton(button PadButton, isDown bool) {
	state := feed.state
	if button < 0 || button >= padButtonCount {
		return
	}
	if isDown == state.pad.held[button] {
		return
	}
	state.pad.held[button] = isDown
	if isDown {
		state.pad.now[button] |= pressed
		return
	}
	state.pad.now[button] |= released // not read by the pad's own queries, but HasInput counts it
}

// PadDown tells whether a game pad's button is held.
func (state *State) PadDown(button PadButton) bool {
	return button >= 0 && button < padButtonCount && state.pad.held[button]
}

// PadPressed tells whether a game pad's button went down this frame.
func (state *State) PadPressed(button PadButton) bool {
	return button >= 0 && button < padButtonCount && state.pad.now[button].has(pressed)
}

// SetStick sets a game pad's main stick (a console's circle pad, a pad's left stick), from -1 to
// 1 each way, right and up positive, and exactly 0 inside the backend's dead zone: AnyHeld counts
// any other value as the stick held. A value past ±1 is kept at ±1, and one that is not a number
// or is infinite (a driver's glitch) is taken as the stick at rest.
func (feed Feed) SetStick(x, y float64) {
	feed.state.stickX, feed.state.stickY = stickAxis(x), stickAxis(y)
}

// SetRightStick sets a game pad's second stick (a New 3DS's C-stick, a pad's right one), as
// SetStick.
func (feed Feed) SetRightStick(x, y float64) {
	feed.state.rightStickX, feed.state.rightStickY = stickAxis(x), stickAxis(y)
}

// stickAxis is a stick's reading along one axis kept from -1 to 1, and 0 when it is not a number
// or infinite: stored as it came, AnyHeld would count NaN as held for ever, and a program moving
// by it would move to nowhere.
func stickAxis(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	return min(max(value, -1), 1)
}

// Stick is a game pad's main stick where there is one (a console's circle pad, a pad's left
// stick), from -1 to 1 each way, right and up positive; 0 at rest or without one.
func (state *State) Stick() (x, y float64) { return state.stickX, state.stickY }

// RightStick is a game pad's second stick (a New 3DS's C-stick, a pad's right one), as Stick.
func (state *State) RightStick() (x, y float64) { return state.rightStickX, state.rightStickY }
