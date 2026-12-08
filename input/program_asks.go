package input

import "time"

// programAsks is what a program asks through a State besides its window's Requests: a frame
// within a delay (RequestFrame), and the answer to the system's back (TakeBack). A State and every
// Unclaimed copy of it share one, so whichever part of the program asks, the backend hears it.
type programAsks struct {
	frameWanted    time.Time     // the earliest time a frame was asked for; zero = none
	frameDelay     time.Duration // the shortest delay asked since (AskedFrameDelay)
	backPressed    bool          // the system's back, this step (PressBack)
	backTaken      bool          // a part of the program answered it (TakeBack)
	backUnanswered bool          // the last step had a back nobody answered (BackUnanswered)
}

// asks is the state's programAsks, made at its first use (a State's zero value works) and kept for
// the state's life, so asking allocates nothing after that.
func (state *State) asks() *programAsks {
	if state.asked == nil {
		state.asked = &programAsks{}
	}
	return state.asked
}

// RequestFrame asks the backend for another frame within a delay, even if no input arrives: the
// next step of an animation, a caret's blink, a tooltip due. Backends that draw only on demand
// sleep until input arrives or the earliest of these comes; the others draw every frame anyway.
func (state *State) RequestFrame(delay time.Duration) {
	delay = max(delay, 0)
	at, asks := state.now().Add(delay), state.asks()
	if asks.frameWanted.IsZero() {
		asks.frameWanted, asks.frameDelay = at, delay
		return
	}
	asks.frameWanted, asks.frameDelay = minTime(asks.frameWanted, at), min(asks.frameDelay, delay)
}

// minTime is the earlier of two instants.
func minTime(first, second time.Time) time.Time {
	if second.Before(first) {
		return second
	}
	return first
}

// AskedFrameDelay is the shortest delay the program asked for since the request was last taken,
// as it asked it, however long ago, and leaves the request; false when none was made (called by
// the backend). What the frame is for (an animation's next step, or a caret's blink a wait ahead)
// is told by what was asked, not by the time left, which shrinks as the step that asked runs on;
// and an animation that asks for its next frame is animating, even when a wait asked a moment
// before falls due sooner.
func (feed Feed) AskedFrameDelay() (time.Duration, bool) {
	asks := feed.state.asks()
	return asks.frameDelay, !asks.frameWanted.IsZero()
}

// FrameDueIn is how long until the frame asked for with RequestFrame (0 when it is due), as
// TakeFrameRequest gives it, but leaving the request: a loop that sleeps until then, and may be
// woken sooner, takes the request only once its time has come.
func (feed Feed) FrameDueIn() (time.Duration, bool) {
	asks := feed.state.asks()
	if asks.frameWanted.IsZero() {
		return 0, false
	}
	return max(asks.frameWanted.Sub(feed.state.now()), 0), true
}

// TakeFrameRequest returns how long until the frame asked for with RequestFrame (0 when it is
// due) and forgets the request; false when none was made (called by the backend).
func (feed Feed) TakeFrameRequest() (time.Duration, bool) {
	delay, wanted := feed.FrameDueIn()
	asks := feed.state.asks()
	asks.frameWanted, asks.frameDelay = time.Time{}, 0
	return delay, wanted
}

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
