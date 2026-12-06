package input

import "testing"

// The move held back after a click is the next step's: the pointer is there then, and the step
// reads how far it went, so a camera or a hover follows the hand one step late, not never.
func TestAMoveAfterAClickIsTheNextStepsMove(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.MoveCursor(100, 100)
	feed.EndFrame()
	feed.SetButton(MouseLeft, true)
	feed.SetButton(MouseLeft, false)
	feed.MoveCursor(400, 300)
	feed.EndFrame()
	if state.CursorX != 400 || state.CursorY != 300 || state.CursorDeltaX != 300 || state.CursorDeltaY != 200 {
		test.Fatalf("next step: pointer at (%v, %v), moved (%v, %v); want at (400, 300), moved (300, 200)",
			state.CursorX, state.CursorY, state.CursorDeltaX, state.CursorDeltaY)
	}
}

// A second press after the move, in the same step, goes down where the pointer went: the latest
// event is the one the step reads, as for a shortcut's modifier.
func TestAPressAfterTheMoveIsWhereThePointerWent(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.MoveCursor(100, 100)
	feed.EndFrame()
	feed.SetButton(MouseLeft, true)
	feed.SetButton(MouseLeft, false)
	feed.MoveCursor(400, 300)
	feed.SetButton(MouseLeft, true)
	if state.CursorX != 400 || state.CursorY != 300 {
		test.Fatalf("the second press reads at (%v, %v), want (400, 300)", state.CursorX, state.CursorY)
	}
	feed.SetButton(MouseLeft, false)
	if !state.Clicked(MouseLeft) {
		test.Fatal("the second press and release, where the pointer went, is no click")
	}
}

// A drag moves at once: only a release holds a move back.
func TestADragMovesThePointerWithinItsStep(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.MoveCursor(100, 100)
	feed.SetButton(MouseLeft, true)
	feed.MoveCursor(400, 300)
	if state.CursorX != 400 || state.CursorY != 300 {
		test.Fatalf("a drag reads at (%v, %v), want (400, 300)", state.CursorX, state.CursorY)
	}
}

// A pointer that clicks, moves and leaves the window within one step has left: the held move does
// not bring it back.
func TestAPointerThatLeavesAfterAClickAndAMoveIsGone(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.MoveCursor(100, 100)
	feed.SetButton(MouseLeft, true)
	feed.SetButton(MouseLeft, false)
	feed.MoveCursor(400, 300)
	feed.PointerLeaves()
	feed.EndFrame()
	if state.CursorX == 400 || state.CursorY == 300 {
		test.Fatalf("the pointer is at (%v, %v) after it left", state.CursorX, state.CursorY)
	}
}
