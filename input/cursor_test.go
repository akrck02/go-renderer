package input

import "testing"

// CursorX and CursorY are exported fields, so a program may write them: to put the cursor back in
// the middle for mouse-look, say, where LockCursor is the way. The backend's next move then counts
// from where the program put it, and CursorDeltaX takes the whole jump: a camera turned by the
// cursor's movement spins by the distance the program moved it. The movement of a step is what the
// pointer did, whatever a program wrote.
func TestTheCursorsMovementIsWhatThePointerDidWhateverAProgramWrote(test *testing.T) {
	state := NewState()
	state.Feed().MoveCursor(400, 300)
	state.Feed().EndFrame()
	state.CursorX, state.CursorY = 0, 0 // the program puts the cursor somewhere else
	state.Feed().MoveCursor(401, 300)
	if state.CursorDeltaX != 1 || state.CursorDeltaY != 0 {
		test.Errorf("the pointer moved 1,0 and the step's movement is %v,%v", state.CursorDeltaX, state.CursorDeltaY)
	}
}

// A program acts on a click where the pointer is: the guides plant a tree at
// PointOnGround(state.CursorX, state.CursorY) when state.Clicked. A click and then a move away,
// arriving in one step (a frame that took long to draw, a viewer that waits for input and reads
// what came meanwhile), must still be read where the click was, or the tree goes where the
// pointer went after it: read as a shortcut's modifier is, the move belongs to the next step.
func TestAClickFollowedByAMoveInOneStepIsReadWhereItWasClicked(test *testing.T) {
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
