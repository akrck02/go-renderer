package input

// PressBack records the system's back: a phone's back gesture or button (called by the backend).
func (feed Feed) PressBack() { feed.state.asks().backPressed = true }

// TakeBack answers the system's back in this step, and tells whether there was one to answer: the
// part of the program the person is in goes back (a dialog closes, a screen returns to the one
// before) and returns true; any other part asking after it gets false. A back nobody takes leaves
// the program, as a phone's own applications do at their first screen.
func (state *State) TakeBack() bool {
	asks := state.asks()
	if !asks.backPressed || asks.backTaken {
		return false
	}
	asks.backTaken = true
	return true
}

// BackUnanswered tells whether the last step had a back that nobody took, once, for the backend to
// leave the program.
func (feed Feed) BackUnanswered() bool {
	asks := feed.state.asks()
	unanswered := asks.backUnanswered
	asks.backUnanswered = false
	return unanswered
}
