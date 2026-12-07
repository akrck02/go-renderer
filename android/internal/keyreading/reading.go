// Package keyreading reads Android's key events as input, in plain Go so its rules are tested on
// any computer: a key by what the keyboard's layout writes on it, the system's Back, shortcuts that
// type nothing, and a dead key's accent put on the letter after it. The android package reads the
// events in cgo and hands each over as a Press.
package keyreading

import "github.com/akrck02/go-renderer/input"

// Press is a key event as the drawing thread reads it (the android package's key_events.go).
type Press struct {
	Key      input.Key // the input key its code and the keyboard's layout name; KeyUnknown for none
	Back     bool      // the system's Back key or gesture
	Pressed  bool      // pressed, not let go
	Repeated bool      // a press repeated by a key held down
	Shortcut bool      // Control (without Alt) or Meta held: a shortcut types nothing
}

// Reader passes a keyboard's keys on, hardware or on-screen, and what they type, with the
// accents of dead keys put on the letters after them.
type Reader struct {
	accents accentComposer
	// swallowed is a key whose press took a waiting accent back (Backspace), so its release is not
	// passed on either; input.KeyUnknown when none
	swallowed input.Key
	// typing holds what one key types, at most an accent and a letter, so typing allocates nothing
	typing [2]rune
}

// Pass passes a key on. character tells what the key types, as Android's getUnicodeChar does,
// with a dead key's accent in the combiningAccent bit: it is asked only of a press that may type,
// as asking crosses to Java. pass tells whether the program took the key; one it neither knows
// nor types (a volume key) is left to Android.
func (reader *Reader) Pass(state *input.State, press Press, character func() int32) bool {
	if press.Back {
		// the program answers it (a dialog closes); one it leaves unanswered leaves the program
		if press.Pressed && !press.Repeated {
			state.Feed().PressBack()
		}
		return true
	}
	if reader.swallowsBackspace(press) {
		return true
	}
	types := false
	if press.Pressed && !press.Shortcut { // Android would give Ctrl+C its letter
		unicode := character()
		types = unicode != 0
		if !press.Repeated || uint32(unicode)&combiningAccent == 0 { // a dead key held waits once
			for _, typed := range reader.accents.typed(reader.typing[:0], unicode) {
				state.Feed().AddCharacter(typed)
			}
		}
	}
	if press.Key == input.KeyUnknown {
		return types
	}
	if press.Pressed && press.Repeated {
		state.Feed().RepeatKey(press.Key)
	} else {
		state.Feed().SetKey(press.Key, press.Pressed)
	}
	return true
}

// swallowsBackspace tells whether a key is a Backspace that takes a waiting accent back, as
// Android's own fields do, or its release: the text field deletes nothing then. Android gives a
// Backspace no character, so the composer cannot see it among the characters typed.
func (reader *Reader) swallowsBackspace(press Press) bool {
	if !press.Pressed && press.Key == reader.swallowed && press.Key != input.KeyUnknown {
		reader.swallowed = input.KeyUnknown
		return true
	}
	if press.Pressed && !press.Repeated && press.Key == input.KeyBackspace && reader.accents.takeBack() {
		reader.swallowed = press.Key
		return true
	}
	return false
}
