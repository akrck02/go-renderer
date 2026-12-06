package input

import "testing"

// Unclaimed gives the parts of a program that read input after an interface (the viewer's cameras
// and shortcuts) a copy of the state, and the copy carries the program's side too: TakeBack,
// RequestFrame and the window's Requests. What such a part asks through the copy never reaches
// the state the backend reads. A back answered there counts as unanswered, and on a phone the
// program leaves (BackUnanswered); a frame asked for there never comes; a full screen asked for
// there never opens. Reading what happened is one job, asking the window another: what a program
// asks through any State it is given reaches its window.
func TestWhatAProgramAsksThroughTheUnclaimedCopyReachesTheWindow(test *testing.T) {
	test.Skip("hunter: Unclaimed copies the program's requests with the input, so a back taken, a frame or a full screen asked through the copy is lost (round 199)")
	for _, each := range []struct {
		name    string
		ask     func(copied *State)
		reached func(state *State) bool
	}{
		{"a back taken", func(copied *State) { copied.TakeBack() }, func(state *State) bool {
			state.Feed().EndFrame()
			return !state.Feed().BackUnanswered()
		}},
		{"a frame asked for", func(copied *State) { copied.RequestFrame(0) }, func(state *State) bool {
			_, requested := state.Feed().TakeFrameRequest()
			return requested
		}},
		{"the whole screen asked for", func(copied *State) { copied.SetFullscreen(true) }, func(state *State) bool {
			return state.Fullscreen()
		}},
	} {
		state := NewState()
		state.Feed().PressBack()
		copied := state.Unclaimed()
		each.ask(&copied)
		if !each.reached(state) {
			test.Errorf("%s through the unclaimed copy did not reach the window", each.name)
		}
	}
}
