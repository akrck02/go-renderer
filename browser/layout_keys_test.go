//go:build js && wasm

package browser

import (
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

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
	test.Skip("hunter: AltGr characters (Control and Alt on Windows) are dropped as a shortcut (severity 2, pre-existing)")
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
	test.Skip("hunter: a key let go while Command is held on a Mac stays held, its keyup never comes (severity 2, pre-existing)")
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
	test.Skip("hunter: on a Spanish layout the page reads + as ] and - as nothing; the desktop reads them as KeyPlus and KeyMinus (severity 2, pre-existing)")
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("BracketRight", "+", false, false, false))
	canvas.keyPressed(keyEvent("Slash", "-", false, false, false))
	if !state.Down(input.KeyPlus) || !state.Down(input.KeyMinus) {
		test.Errorf("the Spanish + and - keys hold KeyPlus %v, KeyMinus %v", state.Down(input.KeyPlus), state.Down(input.KeyMinus))
	}
}
