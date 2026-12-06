package input

import "testing"

// A right click and then a left-button drag, all within one step (a frame that took long to
// draw, a viewer that waits for input): the left button goes down where the right one clicked,
// the pointer moves far, and the left button is let go there. That release ends a drag, not a
// click: a program would otherwise act at once on what it meant to drag.
func TestALeftDragRightAfterARightClickInOneStepIsNoClick(test *testing.T) {
	test.Skip("hunter: MoveCursor holds every move after any button's release in the step, even one made while another button is held (a drag), so the drag's wandering is never noted and its release reads as a click where the drag began (severity 2, regression 94dc1bd)")
	state := NewState()
	feed := state.Feed()
	feed.MoveCursor(100, 100)
	feed.EndFrame()
	feed.SetButton(MouseRight, true) // a right click
	feed.SetButton(MouseRight, false)
	feed.SetButton(MouseLeft, true) // then a drag with the left button, from the same place
	feed.MoveCursor(300, 250)
	feed.SetButton(MouseLeft, false)
	if state.Clicked(MouseLeft) {
		test.Errorf("a left release 250 pixels from where it went down reads as a click, with the pointer at (%v, %v)",
			state.CursorX, state.CursorY)
	}
}
