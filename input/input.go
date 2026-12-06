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

import "time"

// State is the input state for the current frame.
type State struct {
	// Requests are what the program asks of its window (requests.go): kept beside the step's
	// input, as both travel to the program together, but a job of their own.
	Requests
	// keys and mouse buttons: which are held, and what happened to each during this step
	keysHeld     [keyCount]bool
	keysNow      [keyCount]stepEvents
	buttonsHeld  [mouseButtonCount]bool
	buttonsNow   [mouseButtonCount]stepEvents
	pad          padButtons            // a game pad's buttons and the names it prints (pad.go)
	lastKeyPress keyPressRecord        // the key press before, for PressedTwice
	clicks       [mouseButtonCount]int // clicks of the last press this step: 1, 2 (double), 3…
	lastPress    pressRecord
	// heldFrom is where each mouse button went down, reach how far the pointer may wander from
	// there and still click (ClickDistancePixels, or TapDistancePixels for a finger), and wandered
	// whether it has gone farther, which makes the release no click; heldFromKnown is false for a
	// press before any position was known, measured from the first one reported instead
	heldFrom      [mouseButtonCount][2]float64
	heldFromKnown [mouseButtonCount]bool
	reach         [mouseButtonCount]float64
	wandered      [mouseButtonCount]bool
	characters    []rune
	oneAtATime    int // how many of characters came one at a time (AddCharacter, Enter)
	// CursorX and CursorY are the cursor's position in window coordinates, where the pointer last
	// was. A program may write them, but that moves no pointer: CursorDeltaX and CursorDeltaY, and
	// whether a press and release make a click or a double click, are what the pointer did,
	// whatever a program wrote (LockCursor is the way to turn a camera by the mouse without the
	// cursor leaving the window).
	CursorX, CursorY float64
	CursorDeltaX     float64
	CursorDeltaY     float64
	ScrollDelta      float64 // vertical scroll since the previous frame
	ScrollDeltaX     float64 // horizontal scroll since the previous frame (trackpads, tilting wheels)
	// stickX, stickY, rightStickX and rightStickY are a game pad's sticks (Stick, RightStick),
	// set by the backend every frame (Feed.SetStick).
	stickX, stickY           float64
	rightStickX, rightStickY float64
	hasCursorPosition        bool
	// pointerX and pointerY are where the pointer last reported it was, which the movement, a
	// press's wandering and a double click's distance count from: CursorX and CursorY may have been
	// written by the program since
	pointerX, pointerY float64
	leaving            bool // the pointer goes off the window when this frame ends (PointerLeaves)
	// movedAfterRelease holds a move made after a button was let go in this step, for the next step
	// to read: the release is read where it happened (MoveCursor).
	movedAfterRelease  bool
	movedToX, movedToY float64
	mouseClaimed       bool
	keyboardClaimed    bool
	FramebufferWidth   int // updated by the backend
	FramebufferHeight  int
	WindowWidth        int // window size in cursor coordinates
	WindowHeight       int
	// Now tells the time, for double clicks; nil = time.Now. Tests set it to a fake clock.
	Now func() time.Time
	// asked is a frame asked for and the system's back (programAsks), shared with every Unclaimed
	// copy; made at its first use
	asked            *programAsks
	touches          []Touch // the fingers on the screen now (touch.go)
	unclaimedTouches []Touch // the touches Unclaimed last gave its copy, kept to be filled again
	// fingersDown counts every finger put down: Android and the browsers give a new finger the
	// lowest number free, so a finger lifted and put down again keeps its number, and only the
	// count tells it from the one before (touch.go)
	fingersDown uint64
}

// programAsks is what a program asks through a State besides its window's Requests: a frame
// within a delay (RequestFrame), and the answer to the system's back (TakeBack). A State and every
// Unclaimed copy of it share one, so whichever part of the program asks, the backend hears it.
type programAsks struct {
	frameWanted    time.Time // the earliest time a frame was asked for; zero = none
	backPressed    bool      // the system's back, this step (PressBack)
	backTaken      bool      // a part of the program answered it (TakeBack)
	backUnanswered bool      // the last step had a back nobody answered (BackUnanswered)
}

// asks is the state's programAsks, made at its first use (a State's zero value works) and kept for
// the state's life, so asking allocates nothing after that.
func (state *State) asks() *programAsks {
	if state.asked == nil {
		state.asked = &programAsks{}
	}
	return state.asked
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

// NewState returns an empty input state.
func NewState() *State { return &State{} }

func (state *State) now() time.Time {
	if state.Now != nil {
		return state.Now()
	}
	return time.Now()
}

// Time is the time now, by Now when it is set (a test's fake clock).
func (state *State) Time() time.Time { return state.now() }

// RequestFrame asks the backend for another frame within a delay, even if no input arrives: the
// next step of an animation, a caret's blink, a tooltip due. Backends that draw only on demand
// sleep until input arrives or the earliest of these comes; the others draw every frame anyway.
func (state *State) RequestFrame(delay time.Duration) {
	at, asks := state.now().Add(max(delay, 0)), state.asks()
	if asks.frameWanted.IsZero() || at.Before(asks.frameWanted) {
		asks.frameWanted = at
	}
}

// TakeFrameRequest returns how long until the frame asked for with RequestFrame (0 when it is
// due) and forgets the request; false when none was made (called by the backend).
func (feed Feed) TakeFrameRequest() (time.Duration, bool) {
	asks := feed.state.asks()
	if asks.frameWanted.IsZero() {
		return 0, false
	}
	delay := max(asks.frameWanted.Sub(feed.state.now()), 0)
	asks.frameWanted = time.Time{}
	return delay, true
}

// HasInput tells whether anything arrived during this step: keys, characters, mouse or pad
// buttons, pointer movement or scrolling.
func (feed Feed) HasInput() bool {
	state := feed.state
	return state.keysNow != [keyCount]stepEvents{} || len(state.characters) > 0 ||
		state.buttonsNow != [mouseButtonCount]stepEvents{} || state.pad.now != [padButtonCount]stepEvents{} ||
		state.CursorDeltaX != 0 || state.CursorDeltaY != 0 || state.ScrollDelta != 0 || state.ScrollDeltaX != 0
}

// AnyHeld tells whether a key, a mouse or pad button is being held down, or a stick pushed away
// from the middle: a program that draws on demand keeps drawing while one is, since holding a key
// (walking forward) sends no events.
func (state *State) AnyHeld() bool {
	return state.keysHeld != [keyCount]bool{} || state.buttonsHeld != [mouseButtonCount]bool{} ||
		state.pad.held != [padButtonCount]bool{} ||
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
	state.keysNow, state.buttonsNow, state.pad.now = [keyCount]stepEvents{}, [mouseButtonCount]stepEvents{}, [padButtonCount]stepEvents{}
	state.applyHeldMove() // the move after a release is the next step's
	for _, modifier := range modifierKeys {
		if letGoNow[modifier].has(letGoAtStepEnd) {
			state.keysHeld[modifier] = false
			state.keysNow[modifier] = released // its release is the next step's input
		}
	}
	state.characters, state.oneAtATime = state.characters[:0], 0
	state.mouseClaimed, state.keyboardClaimed = false, false
	asks := state.asks()
	asks.backUnanswered = asks.backUnanswered || (asks.backPressed && !asks.backTaken)
	asks.backPressed, asks.backTaken = false, false
	if state.leaving {
		// far outside the window, with no movement from there to the next touch
		state.CursorX, state.CursorY, state.hasCursorPosition, state.leaving = -1e6, -1e6, false, false
		state.pointerX, state.pointerY = state.CursorX, state.CursorY
	}
}
