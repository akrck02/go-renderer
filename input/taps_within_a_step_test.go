package input

import "testing"

// Two taps that arrive within one step (a slow frame on a phone, two fingers in quick turn) are
// each read where they were: the second finger's move waits after the first tap's release, and
// its press makes it at once, so the second tap is pressed, counted and read at its own place.

// Two taps far apart are two single taps, the second read where it was, not a double tap
// measured from where the first one was.
func TestTwoTapsFarApartInOneStepAreEachReadWhereTheyWere(test *testing.T) {
	state := NewState()
	var pointer TouchPointer
	pointer.Begin(state, 1, 100, 100, 1)
	pointer.End(state, 1, 100, 100, 1)
	pointer.Begin(state, 2, 400, 300, 1)
	if clicks := state.Clicks(MouseLeft); clicks != 1 {
		test.Fatalf("the second tap, far from the first, counts as click %d, want 1", clicks)
	}
	pointer.End(state, 2, 400, 300, 1)
	if !state.Clicked(MouseLeft) || state.CursorX != 400 || state.CursorY != 300 {
		test.Fatalf("the step reads a click %v at (%v, %v), want one at the second tap's (400, 300)",
			state.Clicked(MouseLeft), state.CursorX, state.CursorY)
	}
}

// Two taps on the same place within one step are a double tap, as they are across two steps.
func TestTwoTapsOnOnePlaceInOneStepAreADoubleTap(test *testing.T) {
	state := NewState()
	var pointer TouchPointer
	pointer.Begin(state, 1, 100, 100, 1)
	pointer.End(state, 1, 100, 100, 1)
	pointer.Begin(state, 2, 102, 101, 1)
	if clicks := state.Clicks(MouseLeft); clicks != 2 {
		test.Fatalf("a second tap on the same place counts as click %d, want 2", clicks)
	}
}
