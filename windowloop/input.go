package windowloop

import (
	"math"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/input"
)

var keysFromGLFW = map[glfw.Key]input.Key{
	glfw.KeyA: input.KeyA, glfw.KeyB: input.KeyB, glfw.KeyC: input.KeyC, glfw.KeyD: input.KeyD, glfw.KeyE: input.KeyE,
	glfw.KeyF: input.KeyF, glfw.KeyG: input.KeyG, glfw.KeyH: input.KeyH, glfw.KeyI: input.KeyI, glfw.KeyJ: input.KeyJ,
	glfw.KeyK: input.KeyK, glfw.KeyL: input.KeyL, glfw.KeyM: input.KeyM, glfw.KeyN: input.KeyN, glfw.KeyO: input.KeyO,
	glfw.KeyP: input.KeyP, glfw.KeyQ: input.KeyQ, glfw.KeyR: input.KeyR, glfw.KeyS: input.KeyS, glfw.KeyT: input.KeyT,
	glfw.KeyU: input.KeyU, glfw.KeyV: input.KeyV, glfw.KeyW: input.KeyW, glfw.KeyX: input.KeyX, glfw.KeyY: input.KeyY,
	glfw.KeyZ: input.KeyZ,
	glfw.Key0: input.Key0, glfw.Key1: input.Key1, glfw.Key2: input.Key2, glfw.Key3: input.Key3, glfw.Key4: input.Key4,
	glfw.Key5: input.Key5, glfw.Key6: input.Key6, glfw.Key7: input.Key7, glfw.Key8: input.Key8, glfw.Key9: input.Key9,
	glfw.KeyUp: input.KeyUp, glfw.KeyDown: input.KeyDown, glfw.KeyLeft: input.KeyLeft, glfw.KeyRight: input.KeyRight,
	glfw.KeySpace: input.KeySpace, glfw.KeyTab: input.KeyTab, glfw.KeyEnter: input.KeyEnter, glfw.KeyEscape: input.KeyEscape,
	glfw.KeyLeftShift: input.KeyShift, glfw.KeyRightShift: input.KeyShift,
	glfw.KeyLeftControl: input.KeyControl, glfw.KeyRightControl: input.KeyControl,
	glfw.KeyLeftAlt: input.KeyAlt, glfw.KeyRightAlt: input.KeyAlt,
	glfw.KeyKPAdd: input.KeyPlus, glfw.KeyKPSubtract: input.KeyMinus,
	glfw.KeyPageUp: input.KeyPageUp, glfw.KeyPageDown: input.KeyPageDown,
	glfw.KeyLeftBracket: input.KeyLeftBracket, glfw.KeyRightBracket: input.KeyRightBracket,
	glfw.KeyComma: input.KeyComma, glfw.KeyPeriod: input.KeyPeriod,
	glfw.KeyBackspace: input.KeyBackspace, glfw.KeyDelete: input.KeyDelete,
	glfw.KeyHome: input.KeyHome, glfw.KeyEnd: input.KeyEnd,
	glfw.KeyLeftSuper: input.KeySuper, glfw.KeyRightSuper: input.KeySuper,
	glfw.KeyF1: input.KeyF1, glfw.KeyF2: input.KeyF2, glfw.KeyF3: input.KeyF3, glfw.KeyF4: input.KeyF4,
	glfw.KeyF5: input.KeyF5, glfw.KeyF6: input.KeyF6, glfw.KeyF7: input.KeyF7, glfw.KeyF8: input.KeyF8,
	glfw.KeyF9: input.KeyF9, glfw.KeyF10: input.KeyF10, glfw.KeyF11: input.KeyF11, glfw.KeyF12: input.KeyF12,
}

// keysByCharacter are keys known by the character they write on the keyboard's own layout, not by
// where they sit: GLFW names keys after the US layout, where + is on the = key, but on a Spanish
// keyboard + has a key of its own, where the US layout has ], and - sits where it has /. The US
// = and - places are known so (keysFromGLFW leaves them out): the Spanish ¡, the Swiss ', the
// German ß or a dead accent there is neither KeyPlus nor KeyMinus, as on Android.
var keysByCharacter = map[string]input.Key{"+": input.KeyPlus, "=": input.KeyPlus, "-": input.KeyMinus}

// keysByUnnamedPlace are the US = and - places, read by where they sit only when GLFW cannot name
// what they write (X11 without its keyboard extension, a Wayland layout it fails to read): with
// nothing known of the layout, the US one is the likeliest.
var keysByUnnamedPlace = map[glfw.Key]input.Key{glfw.KeyEqual: input.KeyPlus, glfw.KeyMinus: input.KeyMinus}

// keyOf is the input key a GLFW key stands for: by the character it writes on the keyboard's layout
// (name, as glfw.GetKeyName gives it, "" when it cannot tell) when that is one of keysByCharacter,
// or else by its place.
func keyOf(key glfw.Key, name string) (input.Key, bool) {
	if mapped, found := keysByCharacter[name]; found {
		return mapped, true
	}
	if mapped, found := keysByUnnamedPlace[key]; found && name == "" {
		return mapped, true
	}
	mapped, known := keysFromGLFW[key]
	return mapped, known
}

var cursorShapesToGLFW = map[input.CursorShape]glfw.StandardCursor{
	input.CursorArrow:            glfw.ArrowCursor,
	input.CursorText:             glfw.IBeamCursor,
	input.CursorHand:             glfw.HandCursor,
	input.CursorResizeHorizontal: glfw.HResizeCursor,
	input.CursorResizeVertical:   glfw.VResizeCursor,
	input.CursorMove:             glfw.ResizeAllCursor,
}

var mouseButtonsFromGLFW = map[glfw.MouseButton]input.MouseButton{
	glfw.MouseButtonLeft:   input.MouseLeft,
	glfw.MouseButtonRight:  input.MouseRight,
	glfw.MouseButtonMiddle: input.MouseMiddle,
}

// heldKeys are the keys a window holds, by scancode (the key's place on the keyboard): what each
// was read as when pressed, so its release lets go of that same input key.
type heldKeys map[int]input.Key

// holds tells whether some key held was read as this input key.
func (held heldKeys) holds(key input.Key) bool {
	for _, heldAs := range held {
		if heldAs == key {
			return true
		}
	}
	return false
}

// forwardKey gives the state a GLFW key event. Two places can stand for one input key (both Shifts,
// both Controls, Alts and Supers, = and the keypad's +): letting go of one lets go of the input
// key only when no other place held stands for it, as the browser's canvas does.
func forwardKey(state *input.State, held heldKeys, key glfw.Key, scancode int, action glfw.Action) {
	mapped, known := keyOf(key, glfw.GetKeyName(key, scancode))
	if pressedAs, found := held[scancode]; found {
		mapped, known = pressedAs, true // released or repeated as it was read when pressed
	}
	if !known {
		return
	}
	switch action {
	case glfw.Repeat:
		state.Feed().RepeatKey(mapped)
	case glfw.Press:
		held[scancode] = mapped
		state.Feed().SetKey(mapped, true)
	default:
		delete(held, scancode)
		if !held.holds(mapped) {
			state.Feed().SetKey(mapped, false)
		}
	}
}

// ForwardInput sends GLFW keyboard, mouse, scroll and text events into an input.State, and
// gives it the system clipboard.
func ForwardInput(window *glfw.Window, state *input.State) {
	forwardKeyboard(window, state)
	forwardPointer(window, state)
	followContentScale(window, state)
	state.Clipboard = windowClipboard{}
	watchSizes(window)
	UpdateSizes(window, state)
	readCursorIfInside(window, state)
}

// forwardKeyboard sends a window's keys and the text typed into the state. Losing the focus lets
// go of every key, and of the window's own count of the keys held.
func forwardKeyboard(window *glfw.Window, state *input.State) {
	held := heldKeys{}
	window.SetKeyCallback(func(_ *glfw.Window, key glfw.Key, scancode int, action glfw.Action, _ glfw.ModifierKey) {
		forwardKey(state, held, key, scancode, action)
	})
	window.SetCharCallback(func(_ *glfw.Window, character rune) { state.Feed().AddCharacter(character) })
	window.SetFocusCallback(func(focused *glfw.Window, hasFocus bool) {
		if !hasFocus {
			clear(held) // the state lets go of every key, and the window hears of no release
		}
		focusChanged(focused, state, hasFocus)
	})
}

// forwardPointer sends a window's mouse buttons, pointer and scrolling into the state.
func forwardPointer(window *glfw.Window, state *input.State) {
	window.SetMouseButtonCallback(func(pressed *glfw.Window, button glfw.MouseButton, action glfw.Action, _ glfw.ModifierKey) {
		if mapped, known := mouseButtonsFromGLFW[button]; known {
			state.Feed().SetButton(mapped, action == glfw.Press)
		}
		if action == glfw.Release && !anyButtonHeld(state) && !cursorInside(pressed) {
			state.Feed().PointerLeaves() // a drag that ended off the window: the pointer is not over it
		}
	})
	window.SetCursorEnterCallback(func(_ *glfw.Window, entered bool) {
		if !entered && !anyButtonHeld(state) { // a drag goes on outside, as GLFW keeps telling where
			state.Feed().PointerLeaves()
		}
	})
	window.SetCursorPosCallback(func(moved *glfw.Window, x, y float64) { moveCursor(moved, state, x, y) })
	window.SetScrollCallback(func(_ *glfw.Window, horizontalScroll, verticalScroll float64) {
		state.Feed().AddScroll(verticalScroll)
		state.Feed().AddHorizontalScroll(horizontalScroll)
	})
}

// followContentScale gives the state the window's sizes again when the screen's scale changes
// (the window moved to a screen of another density), after the callback set before it.
func followContentScale(window *glfw.Window, state *input.State) {
	var previousScale glfw.ContentScaleCallback
	previousScale = window.SetContentScaleCallback(func(scaled *glfw.Window, x, y float32) {
		if previousScale != nil { // watchSizes's, when the window's loop watched it first
			previousScale(scaled, x, y)
		}
		UpdateSizes(scaled, state)
	})
}

// moveCursor gives the state the cursor's place, in layout pixels.
func moveCursor(window *glfw.Window, state *input.State, x, y float64) {
	shrink := missingScaleOf(window) * zoom
	if scale := windowScales[keyFor(window)]; scale != nil {
		scale.cursorShrink = shrink
	}
	state.Feed().MoveCursor(x/shrink, y/shrink)
}

// focusChanged follows the window's focus. Losing it lets go of everything held, whose releases
// would go to another window: a key held while switching away would stay down. Gaining it reads
// where the pointer is, which GLFW tells only once it moves: a click that gives the focus, the
// pointer still, would otherwise come before any position.
func focusChanged(window *glfw.Window, state *input.State, hasFocus bool) {
	if !hasFocus {
		state.Feed().ReleaseEverything()
		return
	}
	readCursorIfInside(window, state)
}

// readCursorIfInside asks GLFW where the pointer is and gives it to the state when it is over the
// window: one outside it is over another window, not this one.
func readCursorIfInside(window *glfw.Window, state *input.State) {
	if !cursorInside(window) {
		return
	}
	x, y := window.GetCursorPos()
	moveCursor(window, state, x, y)
}

// cursorInside tells whether the pointer is over the window.
func cursorInside(window *glfw.Window) bool {
	x, y := window.GetCursorPos()
	sizes := sizesOf(window)
	return x >= 0 && y >= 0 && x < float64(sizes.width) && y < float64(sizes.height)
}

// anyButtonHeld tells whether a mouse button the state knows is held: a drag, which goes on when
// the pointer leaves the window.
func anyButtonHeld(state *input.State) bool {
	for _, button := range mouseButtonsFromGLFW {
		if state.Button(button) {
			return true
		}
	}
	return false
}

// On macOS and Wayland a window on a dense screen is measured in points, and its framebuffer has
// more pixels than the window has points: the framebuffer carries the screen's scale. On X11 (and
// Windows) a window is measured in pixels, framebuffer and window match, and the scale is only in
// the window's content scale (Xft.dpi on X11). An interface laid out by the window's size would then
// be drawn at half size on a screen of twice the density. So the window's size and the cursor are
// given in layout pixels: divided by the scale the framebuffer does not carry.

// smallestZoom is the smallest zoom SetZoom gives: a hundred times smaller than the screen's
// scale. A window's side in layout pixels is its side divided by the zoom, so a much smaller one
// (1e-20) no longer fits an int and the interface would be laid out in a window of negative width;
// at a hundredth a 20,000-pixel window is 2,000,000 layout pixels, which fits even a 32-bit int.
const smallestZoom = 0.01

// zoom is how much larger than the screen's scale the program draws, 1 unless SetZoom changed it.
// Only the main thread uses it.
var zoom = 1.0

// SetZoom makes the program draw that many times larger than the screen's scale (1 for its own
// size), as a browser's zoom does: the window's size and the cursor reach the input state divided
// by it, so an interface laid out by them grows. The next frame comes at once with the new size.
// Call it on the main thread, from an update step. A zoom of 0 or less, NaN or infinity is
// refused; one below smallestZoom is taken as smallestZoom.
func SetZoom(factor float64) {
	if factor <= 0 || math.IsNaN(factor) || math.IsInf(factor, 1) {
		return
	}
	factor = max(factor, smallestZoom)
	if factor == zoom {
		return
	}
	zoom = factor
	Wake()
}

// Zoom is the zoom SetZoom gave, 1 by default.
func Zoom() float64 { return zoom }

// windowScale is how a window's sizes and cursor reach the input state, as UpdateSizes last
// gave them: what they were divided by.
type windowScale struct {
	missing      float64 // the scale the window's framebuffer does not carry (see missingScale)
	zoom         float64 // the zoom its sizes were given with
	cursorShrink float64 // what its cursor's position was last divided by: the pointer can move
	// between a zoom change and UpdateSizes, and then its position is in the new layout pixels
}

// windowScales are the scales of the windows with forwarded input. Only the main thread uses
// them, where GLFW's callbacks run.
var windowScales = map[windowKey]*windowScale{}

// missingScaleOf is the scale a window's framebuffer does not carry, as UpdateSizes last found it.
func missingScaleOf(window *glfw.Window) float64 {
	if scale, found := windowScales[keyFor(window)]; found {
		return scale.missing
	}
	return 1
}

// zoomChanged tells whether SetZoom changed the zoom since a window's sizes were last given.
func zoomChanged(window *glfw.Window) bool {
	scale, found := windowScales[keyFor(window)]
	return found && scale.zoom != zoom
}

// forgetWindow lets go of a window's scale and sizes, once its loop has ended.
func forgetWindow(window *glfw.Window) {
	delete(windowScales, keyFor(window))
	delete(watchedSizes, keyFor(window))
}

// missingScale is how much of the screen's content scale a window's framebuffer does not carry:
// 2 for a window on X11 on a screen of twice the density; 1 where the framebuffer has the scale's
// pixels already (macOS, Wayland), or where the screen is not scaled.
func missingScale(framebufferWidth, windowWidth int, contentScale float32) float64 {
	if framebufferWidth <= 0 || windowWidth <= 0 {
		return 1
	}
	carried := float64(framebufferWidth) / float64(windowWidth)
	return max(float64(contentScale)/carried, 1)
}

// UpdateSizes copies the framebuffer and window sizes into the input state, the window's in layout
// pixels: divided by the scale the framebuffer does not carry, and by the zoom.
func UpdateSizes(window *glfw.Window, state *input.State) {
	sizes := sizesOf(window)
	state.FramebufferWidth, state.FramebufferHeight = sizes.framebufferWidth, sizes.framebufferHeight
	width, height := sizes.width, sizes.height
	missing := missingScale(state.FramebufferWidth, width, sizes.contentScale)
	shrink := missing * zoom
	state.WindowWidth = int(math.Round(float64(width) / shrink))
	state.WindowHeight = int(math.Round(float64(height) / shrink))
	scale, measured := windowScales[keyFor(window)]
	if !measured {
		windowScales[keyFor(window)] = &windowScale{missing: missing, zoom: zoom, cursorShrink: shrink}
		return
	}
	cursorShrink := scale.cursorShrink
	scale.missing, scale.zoom, scale.cursorShrink = missing, zoom, shrink
	if shrink != cursorShrink {
		// the pointer has not moved, but the layout pixels have: until it moves, GLFW says nothing
		state.CursorX *= cursorShrink / shrink
		state.CursorY *= cursorShrink / shrink
	}
}

// CursorLock captures the pointer while the application asks (input.State's LockCursor), for a
// camera turned by the mouse, and releases it when it asks no more.
type CursorLock struct {
	locked bool // the lock applied to the window
}

// Apply captures or releases the pointer when the application's request changed.
func (lock *CursorLock) Apply(window *glfw.Window, state *input.State) {
	if state.CursorLocked() == lock.locked {
		return
	}
	lock.locked = state.CursorLocked()
	if lock.locked {
		window.SetInputMode(glfw.CursorMode, glfw.CursorDisabled)
		return
	}
	window.SetInputMode(glfw.CursorMode, glfw.CursorNormal)
}

// windowClipboard is the system clipboard through GLFW; it must be used on the main thread, where
// update steps run. It needs no window, and once StopGLFW has run (the window closed, the state
// kept) it answers as no clipboard does, where GLFW would panic.
type windowClipboard struct{}

func (windowClipboard) ClipboardText() string {
	glfwState.RLock()
	defer glfwState.RUnlock()
	if !glfwState.running {
		return ""
	}
	return glfw.GetClipboardString()
}

func (windowClipboard) SetClipboardText(text string) {
	glfwState.RLock()
	defer glfwState.RUnlock()
	if glfwState.running {
		glfw.SetClipboardString(text)
	}
}

// CursorShapes shows the pointer shape the application asks for, creating each system cursor once.
type CursorShapes struct {
	current input.CursorShape
	cursors map[input.CursorShape]*glfw.Cursor
}

// Apply shows the pointer shape the state asks for, if it is not already shown.
func (shapes *CursorShapes) Apply(window *glfw.Window, state *input.State) {
	wanted := state.CursorShape()
	if wanted == shapes.current {
		return
	}
	shapes.current = wanted
	if shapes.cursors == nil {
		shapes.cursors = map[input.CursorShape]*glfw.Cursor{}
	}
	cursor, created := shapes.cursors[wanted]
	if !created {
		standard, known := cursorShapesToGLFW[wanted]
		if !known {
			standard = glfw.ArrowCursor
		}
		cursor = glfw.CreateStandardCursor(standard)
		shapes.cursors[wanted] = cursor
	}
	window.SetCursor(cursor)
}
