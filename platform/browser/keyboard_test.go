//go:build js && wasm

package browser

import (
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// The browser still acts on copy, cut, paste and reload, and on nothing else the page answers: a
// Control+S drawn by the program must not open the browser's own save dialog, nor a plain C copy.
func TestTheBrowserKeepsOnlyItsClipboardAndReloadShortcuts(test *testing.T) {
	for _, code := range []string{"KeyC", "KeyX", "KeyV", "KeyR"} {
		if !keepsDefault(code, true) || keepsDefault(code, false) {
			test.Errorf("%s: the browser's own shortcut is not kept, or kept without its modifier", code)
		}
	}
	if keepsDefault("KeyS", true) {
		test.Error("the browser saves the page on Control+S, which the program answers")
	}
}

// A key is let go of as it was read when pressed, and only once no other place stands for it: the
// two Shifts are one KeyShift, so letting go of the first lets go of nothing.
func TestTheKeyboardLetsGoOfAKeyOnlyWhenNoPlaceHoldsIt(test *testing.T) {
	var keys keyboard
	keys.hold("ShiftLeft", heldKey{key: input.KeyShift})
	keys.hold("ShiftRight", heldKey{key: input.KeyShift})
	if _, released := keys.release("ShiftLeft"); released {
		test.Fatal("letting go of one Shift let go of KeyShift while the other is down")
	}
	if key, released := keys.release("ShiftRight"); !released || key != input.KeyShift {
		test.Fatalf("letting go of the last Shift gave %v (%v), want KeyShift", key, released)
	}
	if _, released := keys.release("ShiftRight"); released {
		test.Error("a place let go of twice let go of a key again")
	}
}

// keyEvent is a keydown or keyup event as a browser sends it: the key's place (code), what the
// layout prints (key) and the modifiers held.
func keyEvent(code, key string, control, alt, meta bool) js.Value {
	event := js.ValueOf(map[string]any{"code": code, "key": key, "ctrlKey": control, "altKey": alt,
		"metaKey": meta, "repeat": false})
	event.Set("preventDefault", js.FuncOf(func(js.Value, []js.Value) any { return nil }))
	return event
}

func keyboardCanvas(test *testing.T) (*Canvas, *input.State) {
	test.Helper()
	element := fakePage(test)
	state := input.NewState()
	return &Canvas{element: element, state: state}, state
}

// On Windows a browser reports AltGr as Control and Alt held together, so on a Spanish, German or
// French keyboard "@", "€", "#" and the brackets come with ctrlKey set. They are typing, not a
// shortcut: a name field that cannot take "@" cannot take an email address.
func TestAltGrTypesItsCharacter(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("Digit2", "@", true, true, false))
	if text := state.TypedText(); text != "@" {
		test.Errorf("AltGr+2 on a Spanish layout typed %q, want \"@\"", text)
	}
}

// A dead key types nothing; the letter after it arrives as the composed character, once.
func TestADeadKeyAndItsLetterTypeOneComposedCharacter(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("Quote", "Dead", false, false, false))
	canvas.keyPressed(keyEvent("KeyE", "é", false, false, false))
	if text := state.TypedText(); text != "é" {
		test.Errorf("a dead accent and e typed %q, want \"é\"", text)
	}
}

// On a Mac, a browser sends no keyup for a key let go while Command is held: Command+A ends with
// only Command's keyup. Without it, A stays held after the shortcut until the page loses the
// focus, and a game reading A as "walk left" keeps walking.
func TestAKeyLetGoWhileCommandIsHeldIsReleased(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("MetaLeft", "Meta", false, false, true))
	canvas.keyPressed(keyEvent("KeyA", "a", false, false, true))
	canvas.keyReleased(keyEvent("MetaLeft", "Meta", false, false, false))
	state.Feed().EndFrame()
	if state.Down(input.KeyA) {
		test.Error("A is still held after Command+A was let go")
	}
}

// The cameras zoom with + and -. On the desktop those keys are known by the character they write,
// so on a Spanish keyboard (+ where the US layout has ], - where it has /) they still zoom; the page
// must agree, or the same program zooms on one and not on the other.
func TestPlusAndMinusFollowTheLayoutAsOnTheDesktop(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("BracketRight", "+", false, false, false))
	canvas.keyPressed(keyEvent("Slash", "-", false, false, false))
	if !state.Down(input.KeyPlus) || !state.Down(input.KeyMinus) {
		test.Errorf("the Spanish + and - keys hold KeyPlus %v, KeyMinus %v", state.Down(input.KeyPlus), state.Down(input.KeyMinus))
	}
}

// A key is let go as what it was read as when pressed: on a Spanish keyboard, - pressed and then
// let go with Shift held (which makes it print "_") still lets go of KeyMinus.
func TestAKeyIsReleasedAsItWasPressed(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("Slash", "-", false, false, false))
	canvas.keyReleased(keyEvent("Slash", "_", false, false, false))
	state.Feed().EndFrame()
	if state.Down(input.KeyMinus) {
		test.Error("KeyMinus is still held after its key was let go")
	}
}

// Only the keys pressed while Command was held are let go with it: one pressed before stays held.
func TestLettingGoOfCommandKeepsAKeyPressedBeforeIt(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("KeyW", "w", false, false, false))
	canvas.keyPressed(keyEvent("MetaLeft", "Meta", false, false, true))
	canvas.keyReleased(keyEvent("MetaLeft", "Meta", false, false, false))
	state.Feed().EndFrame()
	if !state.Down(input.KeyW) {
		test.Error("W, pressed before Command, was let go with it")
	}
}

// On a Spanish keyboard + has a key of its own, which writes "*" with Shift. Once read as + without
// Shift, it stays KeyPlus with Shift held, as on the desktop, which reads a key by its unshifted
// character: zooming in with Shift held to go faster still zooms.
func TestTheSpanishPlusKeyStaysPlusWithShift(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("BracketRight", "+", false, false, false))
	canvas.keyReleased(keyEvent("BracketRight", "+", false, false, false))
	state.Feed().EndFrame()
	canvas.keyPressed(keyEvent("ShiftLeft", "Shift", false, false, false))
	canvas.keyPressed(keyEvent("BracketRight", "*", false, false, false))
	if !state.Down(input.KeyPlus) || state.Down(input.KeyRightBracket) {
		test.Errorf("Shift and + hold KeyPlus %v and KeyRightBracket %v, want KeyPlus alone",
			state.Down(input.KeyPlus), state.Down(input.KeyRightBracket))
	}
}

// Each of a modifier's keys holds it: letting go of one Shift, Control or Alt while the other is
// down leaves it held, and letting go of both lets go of it. Typing fast, a hand often presses the
// right Shift while the left is still down; a game that runs with Shift must not stop running
// while its player still holds one.
func TestAModifierIsLetGoWhenBothItsKeysAre(test *testing.T) {
	for name, places := range map[string][2]string{"Shift": {"ShiftLeft", "ShiftRight"}, "Control": {"ControlLeft", "ControlRight"}, "Alt": {"AltLeft", "AltRight"}} {
		canvas, state := keyboardCanvas(test)
		key := keysFromCodes[places[0]]
		canvas.keyPressed(keyEvent(places[0], name, false, false, false))
		canvas.keyPressed(keyEvent(places[1], name, false, false, false))
		canvas.keyReleased(keyEvent(places[0], name, false, false, false))
		state.Feed().EndFrame()
		if !state.Down(key) {
			test.Errorf("%s is up while one of its keys is still held", name)
		}
		canvas.keyReleased(keyEvent(places[1], name, false, false, false))
		state.Feed().EndFrame()
		if state.Down(key) {
			test.Errorf("%s is still down after both its keys were let go", name)
		}
	}
}

// A finger on the canvas when the page loses the focus never sends its lift: the next touch after
// the focus comes back must still be the first finger, the pointer, not a second one.
func TestATouchAfterTheFocusCameBackIsThePointer(test *testing.T) {
	state := input.NewState()
	canvas := &Canvas{state: state}
	canvas.fingers.Begin(state, 1, 10, 10, 1)
	canvas.lostFocus()
	state.Feed().EndFrame()
	canvas.fingers.Begin(state, 2, 50, 50, 1)
	if !state.ButtonPressed(input.MouseLeft) {
		test.Fatal("the first touch after the focus came back did not press the pointer")
	}
	if state.CursorX != 50 || state.CursorY != 50 {
		test.Errorf("the pointer is at %v, %v; want the new touch's 50, 50", state.CursorX, state.CursorY)
	}
}

// Without the layout, a key at the US = or - place that writes something else without Shift is
// known from that press on: the Spanish ' key holds no key, then or later with Shift.
func TestAKeyAtTheUSMinusPlaceWritingSomethingElseIsNoKey(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("Minus", "'", false, false, false))
	pressedAlone := state.Down(input.KeyMinus)
	canvas.keyReleased(keyEvent("Minus", "'", false, false, false))
	state.Feed().EndFrame()
	canvas.keyPressed(keyEvent("ShiftLeft", "Shift", false, false, false))
	canvas.keyPressed(keyEvent("Minus", "?", false, false, false))
	if pressedAlone || state.Down(input.KeyMinus) {
		test.Error("the Spanish ' key holds KeyMinus")
	}
}

// A press with a modifier is read as the desktop reads it, by what its place writes alone, but
// teaches nothing: Option with the US = key (≠ on a Mac) still zooms in, and Control with the
// Spanish - key still zooms out, as it wrote "-" there; after Option with =, Shift with it ("+",
// the US way to zoom in) still zooms in.
func TestAPressWithAModifierIsReadByItsPlaceAndTeachesNothing(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("Equal", "≠", false, true, false))
	canvas.keyPressed(keyEvent("Slash", "-", true, false, false))
	if !state.Down(input.KeyPlus) || !state.Down(input.KeyMinus) {
		test.Errorf("Option with = holds KeyPlus %v, Control with the Spanish - holds KeyMinus %v, want both",
			state.Down(input.KeyPlus), state.Down(input.KeyMinus))
	}
	canvas.keyReleased(keyEvent("Equal", "≠", false, true, false))
	state.Feed().EndFrame()
	canvas.keyPressed(keyEvent("ShiftLeft", "Shift", false, false, false))
	canvas.keyPressed(keyEvent("Equal", "+", false, false, false))
	if !state.Down(input.KeyPlus) {
		test.Error("Shift with the US = key, after Option with it, does not hold KeyPlus")
	}
}

// A key costs only what reading the browser's event costs: its code and key are copied into Go
// strings (two allocations each, the js.Value and the string), and preventDefault crosses into the
// page through syscall/js, which allocates for the call. Nothing of the keyboard's own allocates.
func TestAKeyAllocatesOnlyWhatReadingItsEventCosts(test *testing.T) {
	const readingAPress, readingARelease = 7, 2 // measured with Go 1.27's syscall/js
	canvas, _ := keyboardCanvas(test)
	event := keyEvent("KeyA", "a", false, false, false)
	canvas.keyPressed(event)
	canvas.keyReleased(event)
	if allocations := testing.AllocsPerRun(50, func() { canvas.keyPressed(event) }); allocations > readingAPress {
		test.Errorf("a key press allocated %v times, more than reading its event's %d", allocations, readingAPress)
	}
	if allocations := testing.AllocsPerRun(50, func() { canvas.keyReleased(event) }); allocations > readingARelease {
		test.Errorf("a key release allocated %v times, more than reading its event's %d", allocations, readingARelease)
	}
}

// The page loses the focus while W is held (a walker walking), and gets it back while W is still
// down. Its keydowns now come as repeats, with no first press: the first of them is a press, as
// GLFW makes it, so the walker walks while the key is held, and stops when it is let go.
func TestAKeyStillHeldWhenTheFocusComesBackIsHeld(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("KeyW", "w", false, false, false))
	state.Feed().EndFrame()
	canvas.lostFocus()
	state.Feed().EndFrame()
	repeat := keyEvent("KeyW", "w", false, false, false)
	repeat.Set("repeat", true)
	canvas.keyPressed(repeat)
	if !state.Down(input.KeyW) {
		test.Fatal("W is held and repeating, yet the input reads it as up")
	}
	canvas.keyReleased(keyEvent("KeyW", "w", false, false, false))
	state.Feed().EndFrame()
	if state.Down(input.KeyW) {
		test.Error("W let go is still down")
	}
}

// A key may write more than one character: an Indic layout's conjunct (क्ष, three code points),
// or a letter and its accent kept apart. KeyboardEvent.key holds them all, and all are typed.
func TestAKeyThatWritesSeveralCharactersTypesThemAll(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("KeyQ", "क्ष", false, false, false))
	canvas.keyPressed(keyEvent("KeyE", "é", false, false, false))
	if typed := state.TypedText(); typed != "क्षé" {
		test.Errorf("typed %q, want %q", typed, "क्षé")
	}
}

// A character past the basic plane, two UTF-16 halves in the browser's string, is typed as one
// character, whole: an emoji from the keyboard is not two broken halves.
func TestAKeyWritingACharacterPastTheBasicPlaneTypesItWhole(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("KeyE", "😀", false, false, false))
	canvas.keyPressed(keyEvent("KeyM", "𝄞", false, false, false))
	if typed := state.TypedText(); typed != "😀𝄞" {
		test.Errorf("typed %q, want %q", typed, "😀𝄞")
	}
}
