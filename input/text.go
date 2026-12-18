package input

import "strings"

// typeLineBreak keeps an Enter typed among the characters, where it came, for a field of many
// lines (TypedTextWithLineBreaks).
func (state *State) typeLineBreak(key Key) {
	if key == KeyEnter {
		state.addCharacter('\n')
	}
}

// mostCharactersPerStep is how many characters typed one at a time a step keeps: far more than
// any person types or an input method commits in a frame, and few enough that a flood of events (a
// stuck key, a hostile page) cannot grow the step's text without limit. A whole text given at once
// (TypeText) is not counted against it.
const mostCharactersPerStep = 4096

// AddCharacter records a character typed, after the keyboard layout and dead keys (called by the
// backend for each character event): "ñ" is one character, whatever keys made it. A step keeps
// mostCharactersPerStep of them.
func (feed Feed) AddCharacter(character rune) {
	feed.state.addCharacter(character)
}

// TypeText records a whole text typed in one step, as a paste is: a program, a script or a test
// that types for a person, where AddCharacter is for a backend's events one at a time. It is kept
// whole, however long, as its length is the caller's choice and not a flood's. A '\n' in it is a
// line break, as an Enter is (TypedTextWithLineBreaks), and so are a Windows "\r\n" and a lone '\r'.
func (feed Feed) TypeText(text string) {
	state := feed.state
	afterCarriageReturn := false
	for _, character := range text {
		if character == '\n' && afterCarriageReturn {
			afterCarriageReturn = false
			continue // the second half of a "\r\n", already a line break
		}
		afterCarriageReturn = character == '\r'
		if afterCarriageReturn {
			character = '\n'
		}
		state.characters = append(state.characters, character)
	}
}

// addCharacter keeps a character typed one at a time this step, unless the step already holds
// mostCharactersPerStep of them: the rest of a flood is dropped, not an error the backend could
// act on. A text given whole (TypeText) is not counted.
func (state *State) addCharacter(character rune) {
	if state.oneAtATime >= mostCharactersPerStep {
		return
	}
	state.oneAtATime++
	state.characters = append(state.characters, character)
}

// TypedText returns the characters typed during this step, in order, without line breaks: a
// field of one line takes an Enter, or a pasted text's '\n', as no character.
// TypedTextWithLineBreaks keeps them.
func (state *State) TypedText() string {
	if len(state.characters) == 0 {
		return "" // most steps type nothing: then nothing is made
	}
	text := string(state.characters)
	if !strings.ContainsRune(text, '\n') {
		return text
	}
	return strings.ReplaceAll(text, "\n", "")
}

// TypedTextWithLineBreaks is TypedText with a '\n' for each Enter typed, where it came among the
// characters: a field of many lines types them in order, however many arrive in one step.
func (state *State) TypedTextWithLineBreaks() string { return string(state.characters) }
