package android

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// deadAcute is what Android's getUnicodeChar gives a dead acute key (´): the combining acute, with
// the combiningAccent bit, which is an int32's sign bit, as Java's int carries it.
var deadAcute = func() int32 {
	bits := uint32(0x0301) | combiningAccent
	return int32(bits)
}()

// types is a character function for a key that types one character.
func types(character int32) func() int32 { return func() int32 { return character } }

// pressAndLetGo passes a key's press, then its release, and tells whether the program took both.
func pressAndLetGo(reader *keyReader, state *input.State, press keyPress, character func() int32) bool {
	press.pressed = true
	took := reader.pass(state, press, character)
	press.pressed = false
	return reader.pass(state, press, character) && took
}

// Ctrl+C copies: a shortcut types nothing, as on a desktop, though Android would give it its
// letter, and Android is not even asked; the key itself still reaches the program.
func TestAShortcutTypesNothingButItsKeyIsPressed(test *testing.T) {
	state, reader := input.NewState(), keyReader{}
	asked := 0
	reader.pass(state, keyPress{key: input.KeyC, pressed: true, shortcut: true}, func() int32 { asked++; return 'c' })
	if state.TypedText() != "" || asked != 0 {
		test.Errorf("a shortcut typed %q, and Android was asked %d times", state.TypedText(), asked)
	}
	if !state.Down(input.KeyC) {
		test.Error("the shortcut's key is not held")
	}
}

// A dead key held down repeats; its accent waits once for the next letter, not once per repeat.
func TestADeadKeyHeldDownWaitsOnceForTheNextLetter(test *testing.T) {
	state, reader := input.NewState(), keyReader{}
	reader.pass(state, keyPress{pressed: true}, types(deadAcute))
	reader.pass(state, keyPress{pressed: true, repeated: true}, types(deadAcute))
	reader.pass(state, keyPress{pressed: true, repeated: true}, types(deadAcute))
	reader.pass(state, keyPress{}, types(deadAcute))
	pressAndLetGo(&reader, state, keyPress{key: input.KeyE}, types('e'))
	if typed := state.TypedText(); typed != "é" {
		test.Errorf("a dead acute held, then e, typed %q, want é", typed)
	}
}

// Backspace after a dead key takes the waiting accent back, as Android's own fields do, and
// deletes nothing: neither its press nor its release reaches the text field.
func TestABackspaceTakesAWaitingAccentBackAndDeletesNothing(test *testing.T) {
	state, reader := input.NewState(), keyReader{}
	pressAndLetGo(&reader, state, keyPress{}, types(deadAcute))
	if !pressAndLetGo(&reader, state, keyPress{key: input.KeyBackspace}, types(0)) {
		test.Error("the Backspace that took the accent back was left to Android")
	}
	if state.Typed(input.KeyBackspace) {
		test.Error("the Backspace that took the accent back reached the text field")
	}
	pressAndLetGo(&reader, state, keyPress{key: input.KeyE}, types('e'))
	if typed := state.TypedText(); typed != "e" {
		test.Errorf("after the accent was taken back, e typed %q", typed)
	}
	pressAndLetGo(&reader, state, keyPress{key: input.KeyBackspace}, types(0))
	if !state.Typed(input.KeyBackspace) {
		test.Error("a Backspace with no accent waiting did not reach the text field")
	}
}

// The system's Back (a key, or the gesture) goes back once in the program, not once more for each
// repeat while it is held; Android is told the program took it.
func TestTheBackKeyGoesBackOnceWhileHeld(test *testing.T) {
	state, reader := input.NewState(), keyReader{}
	if !reader.pass(state, keyPress{back: true, pressed: true, repeated: true}, types(0)) {
		test.Error("a held Back was left to Android")
	}
	if state.TakeBack() {
		test.Error("a repeat of a held Back went back")
	}
	reader.pass(state, keyPress{back: true, pressed: true}, types(0))
	if !state.TakeBack() {
		test.Error("a Back pressed did not go back")
	}
}

// A key the program neither knows nor types with (a volume key) is left to Android, which then
// does its own (the volume changes); one that types a character the input has no key for (ñ) is
// the program's.
func TestAKeyThatNeitherNamesNorTypesIsLeftToAndroid(test *testing.T) {
	state, reader := input.NewState(), keyReader{}
	if reader.pass(state, keyPress{pressed: true}, types(0)) {
		test.Error("a key with no name and no character was taken from Android")
	}
	if !reader.pass(state, keyPress{pressed: true}, types('ñ')) || state.TypedText() != "ñ" {
		test.Errorf("a key that types ñ was left to Android, or typed %q", state.TypedText())
	}
}
