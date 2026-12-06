package input

import "time"

// MouseButton is a backend-independent mouse button.
type MouseButton int

// The mouse buttons a State knows.
const (
	MouseLeft MouseButton = iota
	MouseRight
	MouseMiddle
	mouseButtonCount
)

// MultiClickInterval is the longest pause between the presses of a double click, or of a key
// pressed twice (PressedTwice), and MultiClickDistancePixels how far, in window coordinates, the
// pointer may move between a double click's presses.
const (
	MultiClickInterval       = 400 * time.Millisecond
	MultiClickDistancePixels = 4.0
)

// ClickDistancePixels is how far, in window coordinates, a mouse may wander between a button's
// press and its release for the release to be a click (Clicked): a hand never holds perfectly
// still, and anything farther is a drag. TapDistancePixels is the same for a finger
// (TouchPointer), which wobbles more. Window coordinates are layout pixels, the same size on any
// screen, so the distances do not grow with the screen's density but with the pointer: Windows
// starts a mouse drag after 4 pixels (SM_CXDRAG), Android a finger's after 8 dp (touch slop),
// iOS after 10 points.
const (
	ClickDistancePixels = 4.0
	TapDistancePixels   = 8.0
)

// MultiTapDistancePixels is MultiClickDistancePixels for a finger: how far, in layout pixels, a
// double tap's second tap may land from its first. A finger cannot hit one pixel twice; Chromium
// allows 20 DIP, Android 100 dp, and 20 keeps two taps on neighbouring buttons apart.
const MultiTapDistancePixels = 20.0

// pressRecord is the last mouse press, to recognise the next one as part of a double click.
type pressRecord struct {
	button MouseButton
	at     time.Time
	x, y   float64
	count  int
}

func isValidButton(button MouseButton) bool { return button >= 0 && button < mouseButtonCount }

// SetButton records a mouse button transition (called by the backend).
func (feed Feed) SetButton(button MouseButton, isDown bool) {
	feed.setButton(button, isDown, mouseReach)
}

// pressWithFinger presses a mouse button for a finger put down, which may wander farther than a
// mouse and still click, and land farther off for a double tap.
func (feed Feed) pressWithFinger(button MouseButton) { feed.setButton(button, true, fingerReach) }

// pointerReach is how far a pointer may stray and still click: from its press to its release,
// and from one press to the next of a double click.
type pointerReach struct{ click, multiClick float64 }

var (
	mouseReach  = pointerReach{click: ClickDistancePixels, multiClick: MultiClickDistancePixels}
	fingerReach = pointerReach{click: TapDistancePixels, multiClick: MultiTapDistancePixels}
)

// setButton records a mouse button transition made by a pointer of the given reach.
func (feed Feed) setButton(button MouseButton, isDown bool, reach pointerReach) {
	state := feed.state
	if !isValidButton(button) {
		return
	}
	if isDown && !state.buttonsHeld[button] {
		state.applyHeldMove() // pressed where the pointer went after the release
		state.buttonsNow[button] |= pressed
		state.clicks[button] = state.countClicks(button, reach.multiClick)
		state.heldFrom[button], state.wandered[button] = [2]float64{state.pointerX, state.pointerY}, false
		state.heldFromKnown[button] = state.hasCursorPosition
		state.reach[button] = reach.click
	}
	if !isDown && state.buttonsHeld[button] {
		state.buttonsNow[button] |= released
		if !state.wandered[button] {
			state.buttonsNow[button] |= clicked
		}
	}
	state.buttonsHeld[button] = isDown
}

// CancelButton lets go of a held mouse button without a click: the system took the pointer away
// (the window lost the focus, a second finger made a gesture, Android or the browser cancelled a
// press), the person did not let go (called by the backend). A button not held, or one the
// state does not know, is left as it is, as SetButton ignores a button it does not know:
// cancelling whatever a device may hold is safe.
func (feed Feed) CancelButton(button MouseButton) {
	if !isValidButton(button) || !feed.state.buttonsHeld[button] {
		return
	}
	feed.state.wandered[button] = true
	feed.SetButton(button, false)
}

// noteWandering marks the held buttons the pointer has gone too far from to be clicked.
func (state *State) noteWandering() {
	for button, held := range state.buttonsHeld {
		if held && !state.heldFromKnown[button] { // pressed before the pointer was anywhere known
			state.heldFrom[button], state.heldFromKnown[button] = [2]float64{state.pointerX, state.pointerY}, true
			continue
		}
		from := state.heldFrom[button]
		if held && (abs(state.pointerX-from[0]) > state.reach[button] || abs(state.pointerY-from[1]) > state.reach[button]) {
			state.wandered[button] = true
		}
	}
}

// countClicks numbers a press: one more than the previous press when it was the same button,
// soon enough, within distance of it, and itself a click, not a drag; else 1.
func (state *State) countClicks(button MouseButton, distance float64) int {
	now := state.now()
	previous := state.lastPress
	isRepeat := previous.count > 0 && previous.button == button && !state.wandered[button] &&
		now.Sub(previous.at) <= MultiClickInterval &&
		abs(state.pointerX-previous.x) <= distance && abs(state.pointerY-previous.y) <= distance
	count := 1
	if isRepeat {
		count = previous.count + 1
	}
	state.lastPress = pressRecord{button: button, at: now, x: state.pointerX, y: state.pointerY, count: count}
	return count
}

func abs(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}

// MoveCursor records a new cursor position (called by the backend). A move after a button was let
// go in this step waits for the step's end, so a click is read where it happened: a program acts on
// Clicked at CursorX and CursorY, and a hand that clicks and goes on within one step (a frame that
// took long to draw) would act where the pointer went. A move while another button is held is a
// drag, and moves at once.
func (feed Feed) MoveCursor(x, y float64) {
	state := feed.state
	state.leaving = false // a new position: the pointer is back
	if state.letGoThisStep() && state.buttonsHeld == [mouseButtonCount]bool{} {
		state.movedToX, state.movedToY, state.movedAfterRelease = x, y, true
		return
	}
	state.moveCursorNow(x, y)
}

// letGoThisStep tells whether a mouse button was let go during this step.
func (state *State) letGoThisStep() bool {
	for _, events := range state.buttonsNow {
		if events.has(released) {
			return true
		}
	}
	return false
}

// applyHeldMove makes the move held for the step's end now (MoveCursor).
func (state *State) applyHeldMove() {
	if state.movedAfterRelease {
		state.movedAfterRelease = false
		state.moveCursorNow(state.movedToX, state.movedToY)
	}
}

// moveCursorNow puts the cursor at a new position.
func (state *State) moveCursorNow(x, y float64) {
	if state.hasCursorPosition {
		state.CursorDeltaX += x - state.pointerX
		state.CursorDeltaY += y - state.pointerY
	}
	state.CursorX, state.CursorY, state.hasCursorPosition = x, y, true
	state.pointerX, state.pointerY = x, y
	state.noteWandering()
}

// PointerLeaves takes the pointer off the window once this frame ends: a finger lifted from a
// touch screen leaves nothing under it, so no control stays lit as if a mouse rested on it. The
// frame itself still has the pointer where the finger was, for the release to land there.
func (feed Feed) PointerLeaves() { feed.state.leaving = true }

// PixelsPerScrollLine is how many layout pixels make a line of scroll, the unit of ScrollDelta and
// ScrollDeltaX: about a mouse wheel's notch, as browsers count it. A backend whose system scrolls
// by pixels (a browser's wheel, a touchpad's swipe) divides by it.
const PixelsPerScrollLine = 100

// AddScroll records scroll movement (called by the backend).
func (feed Feed) AddScroll(delta float64) { feed.state.ScrollDelta += delta }

// AddHorizontalScroll records sideways scroll movement (called by the backend).
func (feed Feed) AddHorizontalScroll(delta float64) { feed.state.ScrollDeltaX += delta }

// Button reports whether a mouse button is held.
func (state *State) Button(button MouseButton) bool {
	return isValidButton(button) && state.buttonsHeld[button]
}

// ButtonPressed reports whether a mouse button went down during this step.
func (state *State) ButtonPressed(button MouseButton) bool {
	return isValidButton(button) && state.buttonsNow[button].has(pressed)
}

// ButtonReleased reports whether a mouse button went up during this step.
func (state *State) ButtonReleased(button MouseButton) bool {
	return isValidButton(button) && state.buttonsNow[button].has(released)
}

// Clicked reports whether a mouse button was clicked during this step: let go with the pointer
// still within ClickDistancePixels of where it went down (TapDistancePixels for a finger). The end of a drag is no click, even one
// that paused before the release, nor is a release the system made (ReleaseEverything, a second
// finger on a TouchPointer).
func (state *State) Clicked(button MouseButton) bool {
	return isValidButton(button) && state.buttonsNow[button].has(clicked)
}

// Clicks says which click a press during this step was: 1 for a single click, 2 for the second
// press of a double click, 3 for a triple click; 0 when the button was not pressed.
func (state *State) Clicks(button MouseButton) int {
	if !state.ButtonPressed(button) {
		return 0
	}
	return state.clicks[button]
}
