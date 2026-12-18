package input

// Feed is the side of a State that backends write: the keys, buttons, pointer, touches and pads
// they hear of, and the end of each frame. Programs read the State itself and only need Feed to
// play input to their own code in tests. It is a small value that holds the state, so calling
// state.Feed() for each event costs nothing.
type Feed struct {
	state *State
}

// Feed returns the side of the state that backends write.
func (state *State) Feed() Feed { return Feed{state: state} }
