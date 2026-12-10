package desktop

import (
	"math"
	"testing"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/input"
)

func TestAWindowIsLaidOutByTheScaleItsFramebufferDoesNotCarry(test *testing.T) {
	cases := []struct {
		name                          string
		framebufferWidth, windowWidth int
		contentScale                  float32
		want                          float64
	}{
		{"X11 on a screen of twice the density", 2560, 2560, 2, 2},
		{"Wayland or macOS on a screen of twice the density", 2560, 1280, 2, 1},
		{"a screen that is not scaled", 1280, 1280, 1, 1},
		{"X11 at one and a half", 1920, 1920, 1.5, 1.5},
		{"a window not shown yet", 0, 0, 2, 1},
	}
	for _, each := range cases {
		if got := missingScale(each.framebufferWidth, each.windowWidth, each.contentScale); got != each.want {
			test.Errorf("%s: scale %v, want %v", each.name, got, each.want)
		}
	}
}

func TestPlusAndMinusAreKnownByTheCharacterTheyWriteOnAnyLayout(test *testing.T) {
	cases := []struct {
		name string
		key  glfw.Key
		want input.Key
	}{
		{"+ on a Spanish keyboard, where the US layout has ]", glfw.KeyRightBracket, input.KeyPlus},
		{"- on a Spanish keyboard, where the US layout has /", glfw.KeySlash, input.KeyMinus},
		{"= on a US keyboard, which writes + with Shift", glfw.KeyEqual, input.KeyPlus},
		{"the keypad's +, which has no name", glfw.KeyKPAdd, input.KeyPlus},
	}
	names := map[glfw.Key]string{glfw.KeyRightBracket: "+", glfw.KeySlash: "-", glfw.KeyEqual: "="}
	for _, each := range cases {
		if got, known := keyOf(each.key, names[each.key]); !known || got != each.want {
			test.Errorf("%s: read as %v (%v), want %v", each.name, got, known, each.want)
		}
	}
}

// A camera zooms with KeyPlus and KeyMinus. Many layouts write something else on the US = and -
// places, and GLFW names those keys by what they write (glfw.GetKeyName, as tried on Xvfb with the
// Spanish keys and a dead acute): read by their place, they zoomed. Android reads them as neither.
func TestAKeyOnTheUSPlusOrMinusPlaceThatWritesSomethingElseIsNeither(test *testing.T) {
	cases := []struct {
		name    string
		key     glfw.Key
		written string
	}{
		{"the Spanish ¡", glfw.KeyEqual, "¡"},
		{"the Spanish '", glfw.KeyMinus, "'"},
		{"the Swiss '", glfw.KeyMinus, "'"},
		{"the German ß", glfw.KeyMinus, "ß"},
		{"the Czech dead acute", glfw.KeyEqual, "´"},
	}
	for _, each := range cases {
		if got, known := keyOf(each.key, each.written); known {
			test.Errorf("%s: read as key %v, want none", each.name, got)
		}
	}
}

// A zoom that is not a positive, finite number would give the window NaN or zero sizes.
func TestAZoomThatIsNotAPositiveNumberIsRefused(test *testing.T) {
	for _, factor := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		SetZoom(factor)
		if Zoom() != 1 {
			test.Fatalf("SetZoom(%v) made the zoom %v, wanted it left at 1", factor, Zoom())
		}
	}
}

// Hunter q, round 135: the desktop's side of the page's two Shift keys (636abe0).

// Both Shift keys stand for KeyShift. Typing fast, a hand often presses the right Shift while the
// left is still down; letting go of one leaves the other held, so KeyShift must stay down, as the
// page now keeps it, or a game that runs with Shift stops running while its player still holds it.
func TestOnTheDesktopLettingGoOfOneShiftKeepsTheOtherHeld(test *testing.T) {
	window := openScreenTestWindow(test, 400, 300)
	state := input.NewState()
	ForwardInput(window, state)
	pressKey := window.SetKeyCallback(nil) // the callback ForwardInput set, driven here as GLFW would
	window.SetKeyCallback(pressKey)
	pressKey(window, glfw.KeyLeftShift, glfw.GetKeyScancode(glfw.KeyLeftShift), glfw.Press, glfw.ModShift)
	pressKey(window, glfw.KeyRightShift, glfw.GetKeyScancode(glfw.KeyRightShift), glfw.Press, glfw.ModShift)
	pressKey(window, glfw.KeyRightShift, glfw.GetKeyScancode(glfw.KeyRightShift), glfw.Release, glfw.ModShift)
	state.Feed().EndFrame()
	if !state.Down(input.KeyShift) {
		test.Error("KeyShift is up while the left Shift is still held")
	}
}

// keyEvent drives a window's key callback with a key's press or release, as GLFW would; the
// modifiers GLFW passes along are not read (input keeps its own).
func keyEvent(window *glfw.Window, key glfw.Key, action glfw.Action) {
	callback := window.SetKeyCallback(nil)
	window.SetKeyCallback(callback)
	callback(window, key, glfw.GetKeyScancode(key), action, 0)
}

// Once both Shifts are let go, KeyShift is up: counting the keys held never keeps a key down.
func TestLettingGoOfBothShiftsLetsGoOfShift(test *testing.T) {
	window := openScreenTestWindow(test, 400, 300)
	state := input.NewState()
	ForwardInput(window, state)
	keyEvent(window, glfw.KeyLeftShift, glfw.Press)
	keyEvent(window, glfw.KeyRightShift, glfw.Press)
	keyEvent(window, glfw.KeyRightShift, glfw.Release)
	keyEvent(window, glfw.KeyLeftShift, glfw.Release)
	state.Feed().EndFrame()
	if state.Down(input.KeyShift) {
		test.Error("KeyShift is down with both Shift keys let go")
	}
}

// Losing the focus lets go of every key, and of what the window knew was held: a Shift held then
// (its release goes to another window) does not keep KeyShift down after the other is let go.
func TestAShiftHeldWhenTheFocusWasLostIsForgotten(test *testing.T) {
	window := openScreenTestWindow(test, 400, 300)
	state := input.NewState()
	ForwardInput(window, state)
	keyEvent(window, glfw.KeyLeftShift, glfw.Press)
	focus := window.SetFocusCallback(nil)
	window.SetFocusCallback(focus)
	focus(window, false)
	focus(window, true)
	keyEvent(window, glfw.KeyRightShift, glfw.Press)
	keyEvent(window, glfw.KeyRightShift, glfw.Release)
	state.Feed().EndFrame()
	if state.Down(input.KeyShift) {
		test.Error("KeyShift stays down for a Shift held when the window lost the focus")
	}
}

// Control+C sent all at once between two frames reads as Control+C at the step's end (input
// keeps a shortcut's modifier held until then), also when the hand moves from one Control to the
// other in between: the window lets go of KeyControl only with the last Control, and input still
// holds it to the step's end.
func TestAShortcutSentAtOnceAcrossBothControlsIsStillAShortcut(test *testing.T) {
	window := openScreenTestWindow(test, 400, 300)
	state := input.NewState()
	ForwardInput(window, state)
	keyEvent(window, glfw.KeyLeftControl, glfw.Press)
	keyEvent(window, glfw.KeyC, glfw.Press)
	keyEvent(window, glfw.KeyRightControl, glfw.Press)
	keyEvent(window, glfw.KeyLeftControl, glfw.Release)
	keyEvent(window, glfw.KeyC, glfw.Release)
	keyEvent(window, glfw.KeyRightControl, glfw.Release)
	if !state.Down(input.KeyControl) || !state.Pressed(input.KeyC) {
		test.Fatalf("Control held %v and C pressed %v at the step's end, want Control+C",
			state.Down(input.KeyControl), state.Pressed(input.KeyC))
	}
	state.Feed().EndFrame()
	if state.Down(input.KeyControl) {
		test.Error("KeyControl is still down a step after both Controls were let go")
	}
}

// A window opened under a still pointer knows where it is at once, so a click that gives it the
// focus is measured from there; GLFW itself tells a position only once the pointer moves.
func TestAWindowKnowsWhereAStillPointerIsWhenItOpens(test *testing.T) {
	window := openScreenTestWindow(test, 400, 300)
	window.SetCursorPos(120, 80)
	showFor(window, settleWait/4)
	if x, y := window.GetCursorPos(); x != 120 || y != 80 {
		test.Skipf("the window system did not move the pointer (it is at %v, %v)", x, y)
	}
	state := input.NewState()
	ForwardInput(window, state)
	shrink := missingScaleOf(window)
	if state.CursorX != 120/shrink || state.CursorY != 80/shrink {
		test.Errorf("the state's cursor is at %v, %v, want %v, %v", state.CursorX, state.CursorY, 120/shrink, 80/shrink)
	}
	state.Feed().SetButton(input.MouseLeft, true)
	state.Feed().SetButton(input.MouseLeft, false)
	if !state.Clicked(input.MouseLeft) {
		test.Error("a still click right after the window opened is no click")
	}
}

// Losing the focus lets go of what is held, whose releases would reach another window; gaining it
// reads the pointer again, wherever it went meanwhile.
func TestTheFocusLetsGoWhenLostAndReadsThePointerWhenGained(test *testing.T) {
	window := openScreenTestWindow(test, 400, 300)
	state := input.NewState()
	ForwardInput(window, state)
	state.Feed().SetKey(input.KeyW, true)
	focusChanged(window, state, false)
	if state.Down(input.KeyW) {
		test.Error("W is still held after the window lost the focus")
	}
	window.SetCursorPos(200, 150)
	showFor(window, settleWait/4)
	if x, y := window.GetCursorPos(); x != 200 || y != 150 {
		test.Skipf("the window system did not move the pointer (it is at %v, %v)", x, y)
	}
	state.Feed().MoveCursor(-1, -1) // what the state last heard, before the pointer moved away
	focusChanged(window, state, true)
	if shrink := missingScaleOf(window); state.CursorX != 200/shrink || state.CursorY != 150/shrink {
		test.Errorf("after the focus came back the cursor is at %v, %v, want %v, %v", state.CursorX, state.CursorY, 200/shrink, 150/shrink)
	}
}

// Hunter q, round 87: the pointer leaving a desktop window.

// A pointer that leaves the window is off it once the frame ends, as on Android and in the
// browser (PointerLeaves): what was under it is no longer hovered. GLFW sends positions only while
// the pointer is over the window, and this package listens for no leaving, so the state keeps the
// last place inside and a control there stays hovered while the pointer is over another window.
func TestAPointerThatLeavesTheWindowIsOffIt(test *testing.T) {
	window := openScreenTestWindow(test, 400, 300)
	state := input.NewState()
	ForwardInput(window, state)
	window.SetCursorPos(200, 150)
	showFor(window, settleWait/4)
	if x, y := window.GetCursorPos(); x != 200 || y != 150 {
		test.Skipf("the window system did not move the pointer (it is at %v, %v)", x, y)
	}
	state.Feed().EndFrame()
	window.SetCursorPos(600, 500) // past the window's right and bottom edges
	showFor(window, settleWait/4)
	if x, y := window.GetCursorPos(); x != 600 || y != 500 {
		test.Skipf("the window system did not move the pointer off the window (it is at %v, %v)", x, y)
	}
	state.Feed().EndFrame()
	if width, height := window.GetSize(); state.CursorX >= 0 && state.CursorY >= 0 && state.CursorX < float64(width) && state.CursorY < float64(height) {
		test.Errorf("the pointer is off the window, but the state's cursor is at %v, %v, inside it", state.CursorX, state.CursorY)
	}
}

// A drag that leaves the window goes on: the pointer is not taken off while a button is held, so a
// camera turned by a drag past the window's edge keeps turning, as GLFW keeps telling where it is.
func TestADragThatLeavesTheWindowKeepsThePointer(test *testing.T) {
	window := openScreenTestWindow(test, 400, 300)
	state := input.NewState()
	ForwardInput(window, state)
	window.SetCursorPos(200, 150)
	showFor(window, settleWait/4)
	state.Feed().SetButton(input.MouseLeft, true) // the drag's press, as GLFW would give it
	state.Feed().EndFrame()
	window.SetCursorPos(600, 500)
	showFor(window, settleWait/4)
	if x, y := window.GetCursorPos(); x != 600 || y != 500 {
		test.Skipf("the window system did not move the pointer off the window (it is at %v, %v)", x, y)
	}
	state.Feed().EndFrame()
	if state.CursorX < 0 || state.CursorY < 0 {
		test.Errorf("a drag past the window's edge lost the pointer: the state's cursor is at %v, %v", state.CursorX, state.CursorY)
	}
}

// glfw.GetKeyName gives no name when the platform cannot tell what a key writes: X11 without
// its keyboard extension (XKB), or a Wayland keyboard whose layout or symbol it fails to read.
// Then nothing is known of the layout, and the = and - keys, read by their place before
// b069bdc, are not read at all: a camera no longer zooms from the main keys.
func TestTheUSPlusAndMinusKeysStillZoomWhenGLFWCannotNameThem(test *testing.T) {
	unnamed := "" // what glfw.GetKeyName returns when it cannot name a key
	cases := []struct {
		key  glfw.Key
		want input.Key
	}{{glfw.KeyEqual, input.KeyPlus}, {glfw.KeyMinus, input.KeyMinus}}
	for _, each := range cases {
		if got, known := keyOf(each.key, unnamed); !known || got != each.want {
			test.Errorf("GLFW key %v with no name: read as %v (known %v), want %v", each.key, got, known, each.want)
		}
	}
}

// The pointer is captured while the application asks for it, and released when it asks no more.
func TestTheCursorLockFollowsTheApplicationsRequest(test *testing.T) {
	window := openScreenTestWindow(test, 400, 300)
	state, lock := input.NewState(), CursorLock{}
	for _, wanted := range []bool{true, false} {
		state.LockCursor(wanted)
		lock.Apply(window, state)
		if captured := window.GetInputMode(glfw.CursorMode) == glfw.CursorDisabled; captured != wanted {
			test.Errorf("asked for a lock %v, the pointer is captured: %v", wanted, captured)
		}
	}
}
