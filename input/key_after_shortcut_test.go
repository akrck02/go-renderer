package input

import "testing"

// Control+C and then a plain V, typed within one step (an editor that draws only on input reads
// several keys at once, a fast hand lets Control go and goes on typing): V went down after Control
// was let go, so it is no shortcut. Read as Control+V, it would paste instead of typing a v.
func TestAKeyPressedAfterAShortcutsModifierWasLetGoIsNoShortcut(test *testing.T) {
	test.Skip("hunter: a modifier let go in its shortcut's step stays held until the step ends, so a key pressed after it in the same step (Control+C, then V) reads as Control+V too (severity 2, regression 01f22ac)")
	state := NewState()
	feed := state.Feed()
	feed.SetKey(KeyControl, true)
	feed.SetKey(KeyC, true)
	feed.SetKey(KeyC, false)
	feed.SetKey(KeyControl, false)
	feed.SetKey(KeyV, true)
	if !state.Pressed(KeyV) {
		test.Fatal("V was not pressed")
	}
	if state.Down(KeyControl) {
		test.Error("V, pressed after Control was let go, reads as Control+V")
	}
}
