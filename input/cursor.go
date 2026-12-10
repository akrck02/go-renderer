package input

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
