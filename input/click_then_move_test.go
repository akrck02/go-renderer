package input

import "testing"

// A program acts on a click where the pointer is: the guides plant a tree at
// PointOnGround(state.CursorX, state.CursorY) when state.Clicked. A click and then a move away,
// arriving in one step (a frame that took long to draw, a viewer that waits for input and reads
// what came meanwhile), must still be read where the click was, or the tree goes where the
// pointer went after it: read as a shortcut's modifier is, the move belongs to the next step.
func TestAClickFollowedByAMoveInOneStepIsReadWhereItWasClicked(test *testing.T) {
	test.Skip("hunter: a move after a click in the same step moves CursorX and CursorY before the step is read, so a program acting where Clicked happened (the guides' PointOnGround(state.CursorX, state.CursorY)) acts where the pointer went after it (severity 2, pre-existing)")
	state := NewState()
	feed := state.Feed()
	feed.MoveCursor(100, 100)
	feed.EndFrame()
	feed.SetButton(MouseLeft, true)
	feed.SetButton(MouseLeft, false)
	feed.MoveCursor(400, 300) // the hand goes on, before the step is read
	if !state.Clicked(MouseLeft) {
		test.Fatal("the click was not read")
	}
	if state.CursorX != 100 || state.CursorY != 100 {
		test.Errorf("the click reads with the pointer at (%v, %v), where it went after; it was clicked at (100, 100)",
			state.CursorX, state.CursorY)
	}
}
