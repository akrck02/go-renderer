package input

// Requests are what a program asks of its window, and what the window answers for: the pointer's
// shape and lock, the whole screen, the clipboard. They are no part of a step's input, and stay
// until changed. State holds them, so a program asks through the State it is given
// (state.SetCursorShape), and the backend reads them there after each step.
type Requests struct {
	// Clipboard is set by the backend; nil when there is no system clipboard (tests, headless).
	Clipboard    Clipboard
	cursorShape  CursorShape
	cursorLocked bool
	fullscreen   bool
}

// ClipboardText returns the text on the system clipboard, or "" without one.
func (requests *Requests) ClipboardText() string {
	if requests.Clipboard == nil {
		return ""
	}
	return requests.Clipboard.ClipboardText()
}

// SetClipboardText puts a text on the system clipboard, when there is one.
func (requests *Requests) SetClipboardText(text string) {
	if requests.Clipboard != nil {
		requests.Clipboard.SetClipboardText(text)
	}
}

// SetCursorShape asks the backend to show the pointer with a shape; it stays until changed.
func (requests *Requests) SetCursorShape(shape CursorShape) { requests.cursorShape = shape }

// CursorShape is the pointer shape the application asked for.
func (requests *Requests) CursorShape() CursorShape { return requests.cursorShape }

// LockCursor asks the backend to hide and capture the cursor (first-person look) or release it.
func (requests *Requests) LockCursor(lock bool) { requests.cursorLocked = lock }

// CursorLocked reports whether the application asked for a captured cursor.
func (requests *Requests) CursorLocked() bool { return requests.cursorLocked }

// SetFullscreen asks the backend to show the window on the whole screen, or in a window again. It
// stays asked until changed; a browser applies it on the next key or click, as browsers ask, and
// the backend sets it back when the person leaves the whole screen themselves (Escape).
func (requests *Requests) SetFullscreen(on bool) { requests.fullscreen = on }

// Fullscreen reports whether the window is asked to be on the whole screen.
func (requests *Requests) Fullscreen() bool { return requests.fullscreen }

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
