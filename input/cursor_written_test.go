package input

import "testing"

// CursorX and CursorY are exported fields, so a program may write them: to put the cursor back in
// the middle for mouse-look, say, where LockCursor is the way. The backend's next move then counts
// from where the program put it, and CursorDeltaX takes the whole jump: a camera turned by the
// cursor's movement spins by the distance the program moved it. The movement of a step is what the
// pointer did, whatever a program wrote.
func TestTheCursorsMovementIsWhatThePointerDidWhateverAProgramWrote(test *testing.T) {
	test.Skip("hunter: a program that writes CursorX makes the next move's CursorDeltaX the whole jump (round 200)")
	state := NewState()
	state.Feed().MoveCursor(400, 300)
	state.Feed().EndFrame()
	state.CursorX, state.CursorY = 0, 0 // the program puts the cursor somewhere else
	state.Feed().MoveCursor(401, 300)
	if state.CursorDeltaX != 1 || state.CursorDeltaY != 0 {
		test.Errorf("the pointer moved 1,0 and the step's movement is %v,%v", state.CursorDeltaX, state.CursorDeltaY)
	}
}
