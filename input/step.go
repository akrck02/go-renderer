package input

// stepEvents is what happened to a key or a button during one step, one bit each. Held state
// lasts from step to step; these are all forgotten at the step's end (EndFrame), and a byte each
// keeps that a quick clear.
type stepEvents uint8

const (
	pressed        stepEvents = 1 << iota // went down
	released                              // went up (read for mouse buttons; for keys and pad buttons, only HasInput counts it)
	pressedTwice                          // went down a second time in a row, soon after the first (keys)
	typed                                 // went down or was repeated by the system (keys)
	clicked                               // went up where it went down, not after a drag (mouse buttons)
	modified                              // held while another key went down: a shortcut's modifier (keys)
	letGoAtStepEnd                        // a shortcut's modifier let go in its step, up once the step ends (keys)
)

// has tells whether the event happened during this step.
func (events stepEvents) has(event stepEvents) bool { return events&event != 0 }

// HasInput tells whether anything arrived during this step: keys, characters, mouse or pad
// buttons, pointer movement or scrolling.
func (feed Feed) HasInput() bool {
	state := feed.state
	return state.keysNow != [keyCount]stepEvents{} || len(state.characters) > 0 ||
		state.buttonsNow != [mouseButtonCount]stepEvents{} || state.pad.now != [padButtonCount]stepEvents{} ||
		state.CursorDeltaX != 0 || state.CursorDeltaY != 0 || state.ScrollDelta != 0 || state.ScrollDeltaX != 0
}

// AnyHeld tells whether a key, a mouse or pad button is being held down, or a stick pushed away
// from the middle: a program that draws on demand keeps drawing while one is, since holding a key
// (walking forward) sends no events.
func (state *State) AnyHeld() bool {
	return state.keysHeld != [keyCount]bool{} || state.buttonsHeld != [mouseButtonCount]bool{} ||
		state.pad.held != [padButtonCount]bool{} ||
		state.stickX != 0 || state.stickY != 0 || state.rightStickX != 0 || state.rightStickY != 0
}

// ReleaseEverything lets go of every held key, mouse button and pad button, and lifts every finger
// off the screen, for a backend whose window loses the focus: their releases would never arrive,
// a camera would keep turning, and the next touch would read as two fingers. The releases count as
// this step's input.
func (feed Feed) ReleaseEverything() {
	state := feed.state
	feed.ClearTouches()
	for key := range keyCount {
		if state.keysHeld[key] {
			state.letGoNow(key) // the focus went: no release waits for the step's end
		}
	}
	for button := range mouseButtonCount {
		if state.buttonsHeld[button] {
			feed.CancelButton(button) // the person never let go: no click
		}
	}
	for button := range padButtonCount {
		feed.SetPadButton(button, false)
	}
}

// EndFrame clears per-frame movement, presses, typed characters and claims; the backend calls it
// after each update step.
func (feed Feed) EndFrame() {
	state := feed.state
	state.CursorDeltaX, state.CursorDeltaY, state.ScrollDelta, state.ScrollDeltaX = 0, 0, 0, 0
	letGoNow := state.keysNow
	state.keysNow, state.buttonsNow, state.pad.now = [keyCount]stepEvents{}, [mouseButtonCount]stepEvents{}, [padButtonCount]stepEvents{}
	state.applyHeldMove() // the move after a release is the next step's
	for _, modifier := range modifierKeys {
		if letGoNow[modifier].has(letGoAtStepEnd) {
			state.keysHeld[modifier] = false
			state.keysNow[modifier] = released // its release is the next step's input
		}
	}
	state.characters, state.oneAtATime = state.characters[:0], 0
	state.mouseClaimed, state.keyboardClaimed = false, false
	asks := state.asks()
	asks.backUnanswered = asks.backUnanswered || (asks.backPressed && !asks.backTaken)
	asks.backPressed, asks.backTaken = false, false
	if state.leaving {
		// far outside the window, with no movement from there to the next touch
		state.CursorX, state.CursorY, state.hasCursorPosition, state.leaving = -1e6, -1e6, false, false
		state.pointerX, state.pointerY = state.CursorX, state.CursorY
	}
}
