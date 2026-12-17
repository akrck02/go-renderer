package input

import "time"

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

// RepeatKey records that the system repeated a held key (called by the backend). A repeat of a
// key not held is a press, as GLFW makes it: the key went down while the window did not have the
// focus, and is still down now that it has it.
func (feed Feed) RepeatKey(key Key) {
	state := feed.state
	if !isValidKey(key) {
		return
	}
	if !state.keysHeld[key] {
		feed.SetKey(key, true)
		return
	}
	state.keysNow[key] |= typed
	state.typeLineBreak(key)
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
