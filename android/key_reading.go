package android

import "github.com/akrck02/go-renderer/input"

// keyPress is a key event as the drawing thread reads it (input.go's key), in plain Go: the rules
// that follow it are tested on any computer.
type keyPress struct {
	key      input.Key // the input key its code and the keyboard's layout name; KeyUnknown for none
	back     bool      // the system's Back key or gesture
	pressed  bool      // pressed, not let go
	repeated bool      // a press repeated by a key held down
	shortcut bool      // Control (without Alt) or Meta held: a shortcut types nothing
}

// keyReader passes a keyboard's keys on, hardware or on-screen, and what they type, with the
// accents of dead keys put on the letters after them.
type keyReader struct {
	accents accentComposer
	// swallowed is a key whose press took a waiting accent back (Backspace), so its release is not
	// passed on either; input.KeyUnknown when none
	swallowed input.Key
}

// pass passes a key on. character tells what the key types, as Android's getUnicodeChar does,
// with a dead key's accent in the combiningAccent bit: it is asked only of a press that may type,
// as asking crosses to Java. pass tells whether the program took the key; one it neither knows
// nor types (a volume key) is left to Android.
func (reader *keyReader) pass(state *input.State, press keyPress, character func() int32) bool {
	if press.back {
		// the program answers it (a dialog closes); one it leaves unanswered leaves the program
		if press.pressed && !press.repeated {
			state.Feed().PressBack()
		}
		return true
	}
	if reader.swallowsBackspace(press) {
		return true
	}
	types := false
	if press.pressed && !press.shortcut { // Android would give Ctrl+C its letter
		unicode := character()
		types = unicode != 0
		if !press.repeated || uint32(unicode)&combiningAccent == 0 { // a dead key held waits once
			for _, typed := range reader.accents.typed(unicode) {
				state.Feed().AddCharacter(typed)
			}
		}
	}
	if press.key == input.KeyUnknown {
		return types
	}
	if press.pressed && press.repeated {
		state.Feed().RepeatKey(press.key)
	} else {
		state.Feed().SetKey(press.key, press.pressed)
	}
	return true
}

// swallowsBackspace tells whether a key is a Backspace that takes a waiting accent back, as
// Android's own fields do, or its release: the text field deletes nothing then. Android gives a
// Backspace no character, so the composer cannot see it among the characters typed.
func (reader *keyReader) swallowsBackspace(press keyPress) bool {
	if !press.pressed && press.key == reader.swallowed && press.key != input.KeyUnknown {
		reader.swallowed = input.KeyUnknown
		return true
	}
	if press.pressed && !press.repeated && press.key == input.KeyBackspace && reader.accents.takeBack() {
		reader.swallowed = press.key
		return true
	}
	return false
}
