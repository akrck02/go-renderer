package input

import (
	"strings"
	"time"
)

// Key is a backend-independent key code.
type Key int

// The keys a State knows, named for what is printed on them on a US keyboard; KeyUnknown is any
// other key.
const (
	KeyUnknown Key = iota
	KeyA
	KeyB
	KeyC
	KeyD
	KeyE
	KeyF
	KeyG
	KeyH
	KeyI
	KeyJ
	KeyK
	KeyL
	KeyM
	KeyN
	KeyO
	KeyP
	KeyQ
	KeyR
	KeyS
	KeyT
	KeyU
	KeyV
	KeyW
	KeyX
	KeyY
	KeyZ
	Key0
	Key1
	Key2
	Key3
	Key4
	Key5
	Key6
	Key7
	Key8
	Key9
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeySpace
	KeyTab
	KeyEnter
	KeyEscape
	KeyShift
	KeyControl
	KeyAlt
	KeyPlus
	KeyMinus
	KeyPageUp
	KeyPageDown
	KeyLeftBracket
	KeyRightBracket
	KeyComma
	KeyPeriod
	KeyBackspace
	KeyDelete
	KeyHome
	KeyEnd
	KeySuper // the Command key on a Mac, the Windows key elsewhere
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
	keyCount
)

func isValidKey(key Key) bool { return key > KeyUnknown && key < keyCount }

// SetKey records a key transition (called by the backend).
func (feed Feed) SetKey(key Key, isDown bool) {
	state := feed.state
	if !isValidKey(key) {
		return
	}
	if isDown && !state.keysHeld[key] {
		state.keysNow[key] |= pressed | typed
		if state.isSecondPress(key) {
			state.keysNow[key] |= pressedTwice
		}
		state.typeLineBreak(key)
		state.settleModifiers(key)
	}
	if isDown {
		state.keysNow[key] &^= letGoAtStepEnd // pressed again before its step ended
	}
	if !isDown && state.keysHeld[key] && state.keysNow[key].has(modified) {
		// Control+C sent all at once (Control down, C down and up, Control up) between two frames,
		// as an automated test, a remote keyboard or a fast hand sends it, is read at the step's
		// end: Control stays held until then, or the step would read a plain C
		state.keysNow[key] |= letGoAtStepEnd
		return
	}
	if !isDown && state.keysHeld[key] {
		state.keysNow[key] |= released // not read by the key queries, but HasInput counts it
	}
	state.keysHeld[key] = isDown
}

// modifierKeys are the keys a shortcut holds while another goes down.
var modifierKeys = [...]Key{KeyShift, KeyControl, KeyAlt, KeySuper}

// letGoNow lets go of a held key at once, even a modifier whose release waits for the step's end.
func (state *State) letGoNow(key Key) {
	state.keysHeld[key] = false
	state.keysNow[key] = state.keysNow[key]&^(modified|letGoAtStepEnd) | released
}

// settleModifiers sets the modifiers as they were when a key went down, so Down answers for the
// step's latest key: those held modify it, and those already let go in this step (waiting for its
// end) are let go now, or a V typed after Control+C would read as Control+V.
func (state *State) settleModifiers(key Key) {
	for _, modifier := range modifierKeys {
		if modifier == key || !state.keysHeld[modifier] {
			continue
		}
		if state.keysNow[modifier].has(letGoAtStepEnd) {
			state.letGoNow(modifier)
			continue
		}
		state.keysNow[modifier] |= modified
	}
}

// RepeatKey records that the system repeated a held key (called by the backend).
func (feed Feed) RepeatKey(key Key) {
	state := feed.state
	if isValidKey(key) {
		state.keysNow[key] |= typed
		state.typeLineBreak(key)
	}
}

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

// keyPressRecord is a key's press: which key and when; a zero time once it was the second of a pair.
type keyPressRecord struct {
	key Key
	at  time.Time
}

// isSecondPress tells whether a press of a key follows one of the same key, soon enough, with no
// other key pressed between, and keeps it as the press before the next. A pair, once made, is
// forgotten, so a third press starts a new one.
func (state *State) isSecondPress(key Key) bool {
	now, previous := state.now(), state.lastKeyPress
	second := previous.key == key && !previous.at.IsZero() && now.Sub(previous.at) <= MultiClickInterval
	state.lastKeyPress = keyPressRecord{key: key, at: now}
	if second {
		state.lastKeyPress.at = time.Time{}
	}
	return second
}

// Down reports whether a key is held. A modifier (Shift, Control, Alt, Super) answers for the
// step's latest key press: held while that key went down, it reads as held until the step ends, even
// when it was let go in that step, so a shortcut sent all at once between two frames is still a
// shortcut; let go before that key went down, it is up.
func (state *State) Down(key Key) bool { return isValidKey(key) && state.keysHeld[key] }

// KeyAxis reads two opposite keys as one axis, as a stick's: -1 while negative is held, 1 while
// positive is, 0 with neither or both (Left and Right for turning, Minus and Plus for zoom).
func (state *State) KeyAxis(negative, positive Key) float64 {
	axis := 0.0
	if state.Down(negative) {
		axis--
	}
	if state.Down(positive) {
		axis++
	}
	return axis
}

// Pressed reports whether a key went down during this frame.
func (state *State) Pressed(key Key) bool { return isValidKey(key) && state.keysNow[key].has(pressed) }

// PressedTwice tells whether a key went down this frame for the second time in a row: soon after
// its last press (MultiClickInterval), with no other key pressed between, as IntelliJ's double
// Shift. A third press is a first again.
func (state *State) PressedTwice(key Key) bool {
	return isValidKey(key) && state.keysNow[key].has(pressedTwice)
}

// Typed reports whether a key went down or was repeated by the system during this step: what
// text fields use for Backspace or the arrows, so holding them keeps acting.
func (state *State) Typed(key Key) bool { return isValidKey(key) && state.keysNow[key].has(typed) }

// TypedText returns the characters typed during this step, in order.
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
