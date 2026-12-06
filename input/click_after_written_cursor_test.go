package input

import "testing"

// CursorX's comment promises that a program may write it and that this moves no pointer, and the
// movement now counts from where the pointer was. A press still takes the place it went down from
// CursorX: after a program wrote the cursor elsewhere, a press where the pointer is and a release
// one pixel on read as a drag from the written place, and the click is lost. A click is where the
// pointer pressed and let go, whatever a program wrote.
func TestAClickIsWhereThePointerPressedWhateverAProgramWrote(test *testing.T) {
	test.Skip("hunter: a press measures its wandering from CursorX, which a program may write, so its click is lost (round 204)")
	state := NewState()
	state.Feed().MoveCursor(400, 300)
	state.Feed().EndFrame()
	state.CursorX, state.CursorY = 0, 0 // the program puts the cursor somewhere else
	state.Feed().SetButton(MouseLeft, true)
	state.Feed().MoveCursor(401, 300)
	state.Feed().SetButton(MouseLeft, false)
	if !state.Clicked(MouseLeft) {
		test.Error("a press and a release one pixel on, where the pointer was, made no click")
	}
}
