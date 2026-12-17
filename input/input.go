// Package input holds a backend-independent snapshot of keyboard and mouse state.
//
// Window backends (GLFW for OpenGL today, others later) feed events into a State;
// applications, camera controllers and simulations only read from it.
//
// Besides what is held, a State remembers what happened since the last update step. It keeps the
// keys and buttons that went down or up and the keys repeated by the system. It keeps the
// characters typed and how many clicks a press makes (a double click). An interface drawn over
// the view can claim the mouse or the keyboard for a step. Then the camera does not move while a
// slider is dragged or a name typed.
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
	ScrollDelta      float64 // vertical scroll since the previous frame, in lines: a wheel's notches, up positive
	ScrollDeltaX     float64 // horizontal scroll since the previous frame, in lines (trackpads, tilting wheels)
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
