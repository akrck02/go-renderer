package input

import "testing"

// A shortcut sent all at once (Control down, C down, C up, Control up), as an automated test, a
// remote keyboard or a fast hand sends it between two frames, is read at the step's end: Control
// must still read as held then, or Control+C is a plain C and copies nothing. Once the step ends,
// Control is up, and its release is the next step's input.
func TestAShortcutSentAllAtOnceIsStillAShortcut(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.SetKey(KeyControl, true)
	feed.SetKey(KeyC, true)
	feed.SetKey(KeyC, false)
	feed.SetKey(KeyControl, false)
	if !state.Down(KeyControl) || !state.Pressed(KeyC) || state.Down(KeyC) {
		test.Fatalf("Control held %v, C pressed %v and held %v; want Control+C, C already up",
			state.Down(KeyControl), state.Pressed(KeyC), state.Down(KeyC))
	}
	feed.EndFrame()
	if state.Down(KeyControl) || !feed.HasInput() {
		test.Fatalf("after its step, Control held %v; its release is input %v", state.Down(KeyControl), feed.HasInput())
	}
	feed.EndFrame()
	if feed.HasInput() || state.AnyHeld() {
		test.Fatal("the shortcut is still input, or something held, two steps on")
	}
}

// Control held from an earlier step and let go in this one, just after C went down, made
// Control+C too.
func TestAModifierLetGoInTheStepOfItsShortcutStillCounts(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.SetKey(KeyControl, true)
	feed.EndFrame()
	feed.SetKey(KeyC, true)
	feed.SetKey(KeyControl, false)
	if !state.Down(KeyControl) || !state.Pressed(KeyC) {
		test.Fatalf("Control held %v and C pressed %v, want both", state.Down(KeyControl), state.Pressed(KeyC))
	}
}

// Only a modifier that modified a key waits: Control let go before C went down was no shortcut,
// and a modifier tapped alone is up within its step, as any key is.
func TestAModifierLetGoBeforeTheKeyIsNoShortcut(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.SetKey(KeyControl, true)
	feed.SetKey(KeyControl, false)
	feed.SetKey(KeyC, true)
	if state.Down(KeyControl) {
		test.Fatal("Control let go before C still reads as held")
	}
}

// Losing the focus lets go of a shortcut's modifier at once, as of every key.
func TestLosingTheFocusLetsGoOfAShortcutsModifierAtOnce(test *testing.T) {
	state := NewState()
	feed := state.Feed()
	feed.SetKey(KeyControl, true)
	feed.SetKey(KeyC, true)
	feed.SetKey(KeyControl, false)
	feed.ReleaseEverything()
	if state.Down(KeyControl) || state.AnyHeld() {
		test.Fatal("a shortcut's modifier is still held after the focus was lost")
	}
	feed.EndFrame()
	if state.Down(KeyControl) {
		test.Fatal("a shortcut's modifier came back after the focus was lost")
	}
}
