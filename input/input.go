// Package input holds a backend-independent snapshot of keyboard and mouse state.
//
// Window backends (GLFW for OpenGL today, others later) feed events into a State;
// applications, camera controllers and simulations only read from it.
//
// Besides what is held, a State remembers what happened since the last update step: keys and
// buttons that went down or up, keys repeated by the system, the characters typed and how many
// clicks a press makes (a double click). An interface drawn over the view can claim the mouse or
// the keyboard for a step, so the camera does not move while a slider is dragged or a name typed.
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

// MouseButton is a backend-independent mouse button.
type MouseButton int

// The mouse buttons a State knows.
const (
	MouseLeft MouseButton = iota
	MouseRight
	MouseMiddle
	mouseButtonCount
)

// CursorShape is the look of the mouse pointer.
type CursorShape int

const (
	CursorArrow            CursorShape = iota // the default pointer
	CursorText                                // an I-beam, over text that can be edited
	CursorHand                                // a pointing hand, over something to click
	CursorResizeHorizontal                    // a left-right arrow, over an edge to drag sideways
	CursorResizeVertical                      // an up-down arrow, over an edge to drag up or down
	CursorMove                                // four arrows, over something to drag around
)

// Clipboard is the system clipboard, given by the backend.
type Clipboard interface {
	ClipboardText() string
	SetClipboardText(text string)
}

// MultiClickInterval is the longest pause between the presses of a double click, or of a key
// pressed twice (PressedTwice), and MultiClickDistancePixels how far, in window coordinates, the
// pointer may move between a double click's presses.
const (
	MultiClickInterval       = 400 * time.Millisecond
	MultiClickDistancePixels = 4.0
)

// ClickDistancePixels is how far, in window coordinates, a mouse may wander between a button's
// press and its release for the release to be a click (Clicked): a hand never holds perfectly
// still, and anything farther is a drag. TapDistancePixels is the same for a finger
// (TouchPointer), which wobbles more. Window coordinates are layout pixels, the same size on any
// screen, so the distances do not grow with the screen's density but with the pointer: Windows
// starts a mouse drag after 4 pixels (SM_CXDRAG), Android a finger's after 8 dp (touch slop),
// iOS after 10 points.
const (
	ClickDistancePixels = 4.0
	TapDistancePixels   = 8.0
)

// MultiTapDistancePixels is MultiClickDistancePixels for a finger: how far, in layout pixels, a
// double tap's second tap may land from its first. A finger cannot hit one pixel twice; Chromium
// allows 20 DIP, Android 100 dp, and 20 keeps two taps on neighbouring buttons apart.
const MultiTapDistancePixels = 20.0

// State is the input state for the current frame.
type State struct {
	// keys, mouse buttons and a game pad's buttons (pad.go): which are held, and what happened to
	// each during this step
	keysHeld     [keyCount]bool
	keysNow      [keyCount]stepEvents
	buttonsHeld  [mouseButtonCount]bool
	buttonsNow   [mouseButtonCount]stepEvents
	padHeld      [padButtonCount]bool
	padNow       [padButtonCount]stepEvents
	lastKeyPress keyPressRecord        // the key press before, for PressedTwice
	clicks       [mouseButtonCount]int // clicks of the last press this step: 1, 2 (double), 3…
	lastPress    pressRecord
	// heldFrom is where each mouse button went down, reach how far the pointer may wander from
	// there and still click (ClickDistancePixels, or TapDistancePixels for a finger), and wandered
	// whether it has gone farther, which makes the release no click; heldFromKnown is false for a
	// press before any position was known, measured from the first one reported instead
	heldFrom         [mouseButtonCount][2]float64
	heldFromKnown    [mouseButtonCount]bool
	reach            [mouseButtonCount]float64
	wandered         [mouseButtonCount]bool
	padLayout        PadLayout // which names the pad prints (padlayout.go)
	characters       []rune
	oneAtATime       int     // how many of characters came one at a time (AddCharacter, Enter)
	CursorX, CursorY float64 // cursor position in window coordinates
	CursorDeltaX     float64 // cursor movement since the previous frame
	CursorDeltaY     float64
	ScrollDelta      float64 // vertical scroll since the previous frame
	ScrollDeltaX     float64 // horizontal scroll since the previous frame (trackpads, tilting wheels)
	// stickX, stickY, rightStickX and rightStickY are a game pad's sticks (Stick, RightStick),
	// set by the backend every frame (Feed.SetStick).
	stickX, stickY           float64
	rightStickX, rightStickY float64
	hasCursorPosition        bool
	leaving                  bool // the pointer goes off the window when this frame ends (PointerLeaves)
	// movedAfterRelease holds a move made after a button was let go in this step, for the next step
	// to read: the release is read where it happened (MoveCursor).
	movedAfterRelease   bool
	movedToX, movedToY  float64
	backPressed         bool // the system's back, this step (PressBack)
	backTaken           bool // a part of the program answered it (TakeBack)
	backUnanswered      bool // the last step had a back nobody answered (BackUnanswered)
	cursorLockRequested bool
	fullscreenRequested bool
	cursorShape         CursorShape
	mouseClaimed        bool
	keyboardClaimed     bool
	FramebufferWidth    int // updated by the backend
	FramebufferHeight   int
	WindowWidth         int // window size in cursor coordinates
	WindowHeight        int
	// Clipboard is set by the backend; nil when there is no system clipboard (tests, headless).
	Clipboard Clipboard
	// Now tells the time, for double clicks; nil = time.Now. Tests set it to a fake clock.
	Now func() time.Time
	// frameWanted is the earliest time a frame was asked for (RequestFrame); zero = none.
	frameWanted      time.Time
	touches          []Touch // the fingers on the screen now (touch.go)
	unclaimedTouches []Touch // the touches Unclaimed last gave its copy, kept to be filled again
	// fingersDown counts every finger put down: Android and the browsers give a new finger the
	// lowest number free, so a finger lifted and put down again keeps its number, and only the
	// count tells it from the one before (touch.go)
	fingersDown uint64
}

// stepEvents is what happened to a key or a button during one step, one bit each. Held state
// lasts from step to step; these are all forgotten at the step's end (EndFrame), and a byte each
// keeps that a quick clear.
type stepEvents uint8

const (
	pressed        stepEvents = 1 << iota // went down
	released                              // went up (read for mouse buttons; for keys and pad buttons, only HasInput counts it)
	pressedTwice                          // went down a second time in a row, soon after the first (keys)
	typed                                 // went down or was repeated by the system (keys)
	clicked                               // went up where it went down, not after a drag (mouse buttons)
	modified                              // held while another key went down: a shortcut's modifier (keys)
	letGoAtStepEnd                        // a shortcut's modifier let go in its step, up once the step ends (keys)
)

// has tells whether the event happened during this step.
func (events stepEvents) has(event stepEvents) bool { return events&event != 0 }

// pressRecord is the last mouse press, to recognise the next one as part of a double click.
type pressRecord struct {
	button MouseButton
	at     time.Time
	x, y   float64
	count  int
}

// NewState returns an empty input state.
func NewState() *State { return &State{} }

func isValidKey(key Key) bool { return key > KeyUnknown && key < keyCount }

func isValidButton(button MouseButton) bool { return button >= 0 && button < mouseButtonCount }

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

// SetButton records a mouse button transition (called by the backend).
func (feed Feed) SetButton(button MouseButton, isDown bool) {
	feed.setButton(button, isDown, mouseReach)
}

// pressWithFinger presses a mouse button for a finger put down, which may wander farther than a
// mouse and still click, and land farther off for a double tap.
func (feed Feed) pressWithFinger(button MouseButton) { feed.setButton(button, true, fingerReach) }

// pointerReach is how far a pointer may stray and still click: from its press to its release,
// and from one press to the next of a double click.
type pointerReach struct{ click, multiClick float64 }

var (
	mouseReach  = pointerReach{click: ClickDistancePixels, multiClick: MultiClickDistancePixels}
	fingerReach = pointerReach{click: TapDistancePixels, multiClick: MultiTapDistancePixels}
)

// setButton records a mouse button transition made by a pointer of the given reach.
func (feed Feed) setButton(button MouseButton, isDown bool, reach pointerReach) {
	state := feed.state
	if !isValidButton(button) {
		return
	}
	if isDown && !state.buttonsHeld[button] {
		state.applyHeldMove() // pressed where the pointer went after the release
		state.buttonsNow[button] |= pressed
		state.clicks[button] = state.countClicks(button, reach.multiClick)
		state.heldFrom[button], state.wandered[button] = [2]float64{state.CursorX, state.CursorY}, false
		state.heldFromKnown[button] = state.hasCursorPosition
		state.reach[button] = reach.click
	}
	if !isDown && state.buttonsHeld[button] {
		state.buttonsNow[button] |= released
		if !state.wandered[button] {
			state.buttonsNow[button] |= clicked
		}
	}
	state.buttonsHeld[button] = isDown
}

// CancelButton lets go of a held mouse button without a click: the system took the pointer away
// (the window lost the focus, a second finger made a gesture, Android or the browser cancelled a
// press), the person did not let go (called by the backend). A button not held, or one the
// state does not know, is left as it is, as SetButton ignores a button it does not know:
// cancelling whatever a device may hold is safe.
func (feed Feed) CancelButton(button MouseButton) {
	if !isValidButton(button) || !feed.state.buttonsHeld[button] {
		return
	}
	feed.state.wandered[button] = true
	feed.SetButton(button, false)
}

// noteWandering marks the held buttons the pointer has gone too far from to be clicked.
func (state *State) noteWandering() {
	for button, held := range state.buttonsHeld {
		if held && !state.heldFromKnown[button] { // pressed before the pointer was anywhere known
			state.heldFrom[button], state.heldFromKnown[button] = [2]float64{state.CursorX, state.CursorY}, true
			continue
		}
		from := state.heldFrom[button]
		if held && (abs(state.CursorX-from[0]) > state.reach[button] || abs(state.CursorY-from[1]) > state.reach[button]) {
			state.wandered[button] = true
		}
	}
}

// countClicks numbers a press: one more than the previous press when it was the same button,
// soon enough, within distance of it, and itself a click, not a drag; else 1.
func (state *State) countClicks(button MouseButton, distance float64) int {
	now := state.now()
	previous := state.lastPress
	isRepeat := previous.count > 0 && previous.button == button && !state.wandered[button] &&
		now.Sub(previous.at) <= MultiClickInterval &&
		abs(state.CursorX-previous.x) <= distance && abs(state.CursorY-previous.y) <= distance
	count := 1
	if isRepeat {
		count = previous.count + 1
	}
	state.lastPress = pressRecord{button: button, at: now, x: state.CursorX, y: state.CursorY, count: count}
	return count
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

func (state *State) now() time.Time {
	if state.Now != nil {
		return state.Now()
	}
	return time.Now()
}

func abs(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}

// MoveCursor records a new cursor position (called by the backend). A move after a button was let
// go in this step waits for the step's end, so a click is read where it happened: a program acts on
// Clicked at CursorX and CursorY, and a hand that clicks and goes on within one step (a frame that
// took long to draw) would act where the pointer went. A move while another button is held is a
// drag, and moves at once.
func (feed Feed) MoveCursor(x, y float64) {
	state := feed.state
	state.leaving = false // a new position: the pointer is back
	if state.letGoThisStep() && state.buttonsHeld == [mouseButtonCount]bool{} {
		state.movedToX, state.movedToY, state.movedAfterRelease = x, y, true
		return
	}
	state.moveCursorNow(x, y)
}

// letGoThisStep tells whether a mouse button was let go during this step.
func (state *State) letGoThisStep() bool {
	for _, events := range state.buttonsNow {
		if events.has(released) {
			return true
		}
	}
	return false
}

// applyHeldMove makes the move held for the step's end now (MoveCursor).
func (state *State) applyHeldMove() {
	if state.movedAfterRelease {
		state.movedAfterRelease = false
		state.moveCursorNow(state.movedToX, state.movedToY)
	}
}

// moveCursorNow puts the cursor at a new position.
func (state *State) moveCursorNow(x, y float64) {
	if state.hasCursorPosition {
		state.CursorDeltaX += x - state.CursorX
		state.CursorDeltaY += y - state.CursorY
	}
	state.CursorX, state.CursorY, state.hasCursorPosition = x, y, true
	state.noteWandering()
}

// PressBack records the system's back: a phone's back gesture or button (called by the backend).
func (feed Feed) PressBack() { feed.state.backPressed = true }

// TakeBack answers the system's back in this step, and tells whether there was one to answer: the
// part of the program the person is in goes back (a dialog closes, a screen returns to the one
// before) and returns true; any other part asking after it gets false. A back nobody takes leaves
// the program, as a phone's own applications do at their first screen.
func (state *State) TakeBack() bool {
	if !state.backPressed || state.backTaken {
		return false
	}
	state.backTaken = true
	return true
}

// BackUnanswered tells whether the last step had a back that nobody took, once, for the backend to
// leave the program.
func (feed Feed) BackUnanswered() bool {
	state := feed.state
	unanswered := state.backUnanswered
	state.backUnanswered = false
	return unanswered
}

// PointerLeaves takes the pointer off the window once this frame ends: a finger lifted from a
// touch screen leaves nothing under it, so no control stays lit as if a mouse rested on it. The
// frame itself still has the pointer where the finger was, for the release to land there.
func (feed Feed) PointerLeaves() { feed.state.leaving = true }

// AddScroll records scroll movement (called by the backend).
func (feed Feed) AddScroll(delta float64) { feed.state.ScrollDelta += delta }

// AddHorizontalScroll records sideways scroll movement (called by the backend).
func (feed Feed) AddHorizontalScroll(delta float64) { feed.state.ScrollDeltaX += delta }

// Down reports whether a key is held. A modifier (Shift, Control, Alt, Super) answers for the
// step's latest key press: held while that key went down, it reads as held until the step ends, even
// when it was let go in that step, so a shortcut sent all at once between two frames is still a
// shortcut; let go before that key went down, it is up.
func (state *State) Down(key Key) bool { return isValidKey(key) && state.keysHeld[key] }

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

// Button reports whether a mouse button is held.
func (state *State) Button(button MouseButton) bool {
	return isValidButton(button) && state.buttonsHeld[button]
}

// ButtonPressed reports whether a mouse button went down during this step.
func (state *State) ButtonPressed(button MouseButton) bool {
	return isValidButton(button) && state.buttonsNow[button].has(pressed)
}

// ButtonReleased reports whether a mouse button went up during this step.
func (state *State) ButtonReleased(button MouseButton) bool {
	return isValidButton(button) && state.buttonsNow[button].has(released)
}

// Clicked reports whether a mouse button was clicked during this step: let go with the pointer
// still within ClickDistancePixels of where it went down (TapDistancePixels for a finger). The end of a drag is no click, even one
// that paused before the release, nor is a release the system made (ReleaseEverything, a second
// finger on a TouchPointer).
func (state *State) Clicked(button MouseButton) bool {
	return isValidButton(button) && state.buttonsNow[button].has(clicked)
}

// Clicks says which click a press during this step was: 1 for a single click, 2 for the second
// press of a double click, 3 for a triple click; 0 when the button was not pressed.
func (state *State) Clicks(button MouseButton) int {
	if !state.ButtonPressed(button) {
		return 0
	}
	return state.clicks[button]
}

// ClipboardText returns the text on the system clipboard, or "" without one.
func (state *State) ClipboardText() string {
	if state.Clipboard == nil {
		return ""
	}
	return state.Clipboard.ClipboardText()
}

// SetClipboardText puts a text on the system clipboard, when there is one.
func (state *State) SetClipboardText(text string) {
	if state.Clipboard != nil {
		state.Clipboard.SetClipboardText(text)
	}
}

// SetCursorShape asks the backend to show the pointer with a shape; it stays until changed.
func (state *State) SetCursorShape(shape CursorShape) { state.cursorShape = shape }

// CursorShape is the pointer shape the application asked for.
func (state *State) CursorShape() CursorShape { return state.cursorShape }

// LockCursor asks the backend to hide and capture the cursor (first-person look) or release it.
func (state *State) LockCursor(lock bool) { state.cursorLockRequested = lock }

// CursorLocked reports whether the application asked for a captured cursor.
func (state *State) CursorLocked() bool { return state.cursorLockRequested }

// SetFullscreen asks the backend to show the window on the whole screen, or in a window again. It
// stays asked until changed; a browser applies it on the next key or click, as browsers ask, and
// the backend sets it back when the person leaves the whole screen themselves (Escape).
func (state *State) SetFullscreen(on bool) { state.fullscreenRequested = on }

// Fullscreen reports whether the window is asked to be on the whole screen.
func (state *State) Fullscreen() bool { return state.fullscreenRequested }

// ClaimMouse marks the mouse as used by an interface during this step (the pointer is over a
// panel, or dragging a slider): cameras and shortcuts should leave it alone. See Unclaimed.
func (state *State) ClaimMouse() { state.mouseClaimed = true }

// ClaimKeyboard marks the keyboard as used by an interface during this step (a text field has
// the focus).
func (state *State) ClaimKeyboard() { state.keyboardClaimed = true }

// MouseClaimed tells whether an interface claimed the mouse during this step.
func (state *State) MouseClaimed() bool { return state.mouseClaimed }

// KeyboardClaimed tells whether an interface claimed the keyboard during this step.
func (state *State) KeyboardClaimed() bool { return state.keyboardClaimed }

// Unclaimed returns a copy of the state without what an interface claimed: no buttons, pointer
// movement, scroll or fingers when it has the mouse (a pinch over a panel does not also zoom the
// camera), no keys or characters when it has the keyboard. The viewer gives this copy to its
// cameras and shortcuts. Its touches are its own, valid until the next Unclaimed.
func (state *State) Unclaimed() State {
	copied := *state
	copied.characters = nil
	// the copy may be changed apart; its slice is kept, so a step with fingers down allocates nothing
	state.unclaimedTouches = append(state.unclaimedTouches[:0], state.touches...)
	copied.touches = state.unclaimedTouches
	if state.mouseClaimed {
		copied.buttonsHeld, copied.buttonsNow = [mouseButtonCount]bool{}, [mouseButtonCount]stepEvents{}
		copied.CursorDeltaX, copied.CursorDeltaY, copied.ScrollDelta, copied.ScrollDeltaX = 0, 0, 0, 0
		copied.touches = copied.touches[:0]
	}
	if state.keyboardClaimed {
		copied.keysHeld, copied.keysNow = [keyCount]bool{}, [keyCount]stepEvents{}
	} else {
		copied.characters = state.characters
	}
	return copied
}

// Time is the time now, by Now when it is set (a test's fake clock).
func (state *State) Time() time.Time { return state.now() }

// RequestFrame asks the backend for another frame within a delay, even if no input arrives: the
// next step of an animation, a caret's blink, a tooltip due. Backends that draw only on demand
// sleep until input arrives or the earliest of these comes; the others draw every frame anyway.
func (state *State) RequestFrame(delay time.Duration) {
	at := state.now().Add(max(delay, 0))
	if state.frameWanted.IsZero() || at.Before(state.frameWanted) {
		state.frameWanted = at
	}
}

// TakeFrameRequest returns how long until the frame asked for with RequestFrame (0 when it is
// due) and forgets the request; false when none was made (called by the backend).
func (feed Feed) TakeFrameRequest() (time.Duration, bool) {
	state := feed.state
	if state.frameWanted.IsZero() {
		return 0, false
	}
	delay := max(state.frameWanted.Sub(state.now()), 0)
	state.frameWanted = time.Time{}
	return delay, true
}

// HasInput tells whether anything arrived during this step: keys, characters, mouse or pad
// buttons, pointer movement or scrolling.
func (feed Feed) HasInput() bool {
	state := feed.state
	return state.keysNow != [keyCount]stepEvents{} || len(state.characters) > 0 ||
		state.buttonsNow != [mouseButtonCount]stepEvents{} || state.padNow != [padButtonCount]stepEvents{} ||
		state.CursorDeltaX != 0 || state.CursorDeltaY != 0 || state.ScrollDelta != 0 || state.ScrollDeltaX != 0
}

// AnyHeld tells whether a key, a mouse or pad button is being held down, or a stick pushed away
// from the middle: a program that draws on demand keeps drawing while one is, since holding a key
// (walking forward) sends no events.
func (state *State) AnyHeld() bool {
	return state.keysHeld != [keyCount]bool{} || state.buttonsHeld != [mouseButtonCount]bool{} ||
		state.padHeld != [padButtonCount]bool{} ||
		state.stickX != 0 || state.stickY != 0 || state.rightStickX != 0 || state.rightStickY != 0
}

// ReleaseEverything lets go of every held key, mouse button and pad button, and lifts every finger
// off the screen, for a backend whose window loses the focus: their releases would never arrive,
// a camera would keep turning, and the next touch would read as two fingers. The releases count as
// this step's input.
func (feed Feed) ReleaseEverything() {
	state := feed.state
	feed.ClearTouches()
	for key := range keyCount {
		if state.keysHeld[key] {
			state.letGoNow(key) // the focus went: no release waits for the step's end
		}
	}
	for button := range mouseButtonCount {
		if state.buttonsHeld[button] {
			feed.CancelButton(button) // the person never let go: no click
		}
	}
	for button := range padButtonCount {
		feed.SetPadButton(button, false)
	}
}

// EndFrame clears per-frame movement, presses, typed characters and claims; the backend calls it
// after each update step.
func (feed Feed) EndFrame() {
	state := feed.state
	state.CursorDeltaX, state.CursorDeltaY, state.ScrollDelta, state.ScrollDeltaX = 0, 0, 0, 0
	letGoNow := state.keysNow
	state.keysNow, state.buttonsNow, state.padNow = [keyCount]stepEvents{}, [mouseButtonCount]stepEvents{}, [padButtonCount]stepEvents{}
	state.applyHeldMove() // the move after a release is the next step's
	for _, modifier := range modifierKeys {
		if letGoNow[modifier].has(letGoAtStepEnd) {
			state.keysHeld[modifier] = false
			state.keysNow[modifier] = released // its release is the next step's input
		}
	}
	state.characters, state.oneAtATime = state.characters[:0], 0
	state.mouseClaimed, state.keyboardClaimed = false, false
	state.backUnanswered = state.backUnanswered || (state.backPressed && !state.backTaken)
	state.backPressed, state.backTaken = false, false
	if state.leaving {
		// far outside the window, with no movement from there to the next touch
		state.CursorX, state.CursorY, state.hasCursorPosition, state.leaving = -1e6, -1e6, false, false
	}
}
