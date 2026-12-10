package input

// ClaimMouse marks the mouse as used by an interface during this step (the pointer is over a
// panel, or dragging a slider): cameras and shortcuts should leave it alone. See Unclaimed.
func (state *State) ClaimMouse() { state.mouseClaimed = true }

// ClaimKeyboard marks the keyboard as used by an interface during this step (a text field has
// the focus).
func (state *State) ClaimKeyboard() { state.keyboardClaimed = true }

// MouseClaimed tells whether an interface claimed the mouse during this step.
func (state *State) MouseClaimed() bool { return state.mouseClaimed }

// KeyboardClaimed tells whether an interface claimed the keyboard during this step.
func (state *State) KeyboardClaimed() bool { return state.keyboardClaimed }

// Unclaimed returns a copy of the state without what an interface claimed: no buttons, pointer
// movement, scroll or fingers when it has the mouse (a pinch over a panel does not also zoom the
// camera), no keys or characters when it has the keyboard. The viewer gives this copy to its
// cameras and shortcuts. Its touches are its own, valid until the next Unclaimed. What a part
// asks through it (TakeBack, RequestFrame, the window's Requests) reaches the state it came from.
func (state *State) Unclaimed() State {
	// made before the copy, so the copy shares them: what a part asks through it reaches the window
	state.asks()
	state.Requests.asked()
	copied := *state
	copied.characters = nil
	// the copy may be changed apart; its slice is kept, so a step with fingers down allocates nothing
	state.unclaimedTouches = append(state.unclaimedTouches[:0], state.touches...)
	copied.touches = state.unclaimedTouches
	if state.mouseClaimed {
		copied.buttonsHeld, copied.buttonsNow = [mouseButtonCount]bool{}, [mouseButtonCount]stepEvents{}
		copied.CursorDeltaX, copied.CursorDeltaY, copied.ScrollDelta, copied.ScrollDeltaX = 0, 0, 0, 0
		copied.touches = copied.touches[:0]
	}
	if state.keyboardClaimed {
		copied.keysHeld, copied.keysNow = [keyCount]bool{}, [keyCount]stepEvents{}
	} else {
		copied.characters = state.characters
	}
	return copied
}
