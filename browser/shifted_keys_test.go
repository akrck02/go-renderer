//go:build js && wasm

package browser

import (
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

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

// Each of a modifier's keys holds it: letting go of one Control or Alt while the other is down
// leaves it held, as with Shift, and letting go of both lets go of it.
func TestAModifierIsLetGoWhenBothItsKeysAre(test *testing.T) {
	for name, places := range map[string][2]string{"Control": {"ControlLeft", "ControlRight"}, "Alt": {"AltLeft", "AltRight"}} {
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

// A key that writes + or - without Shift on a known layout is read so the first time it is
// pressed with Shift, from what it writes with Shift at its place; a key that writes some other
// character keeps its place, as does one whose shifted character other layouts share (the Belgian
// $ writes "*" with Shift, as the Spanish + does).
func TestAShiftedKeyIsReadByWhatItWritesWithoutShift(test *testing.T) {
	cases := []struct {
		name      string
		code, key string
		want      input.Key
	}{
		{"the Spanish - key", "Slash", "_", input.KeyMinus},
		{"the Portuguese + key", "BracketLeft", "*", input.KeyPlus},
		{"the US ] key", "BracketRight", "}", input.KeyRightBracket},
		{"the Belgian $ key", "BracketRight", "*", input.KeyRightBracket},
	}
	for _, each := range cases {
		canvas, state := keyboardCanvas(test)
		canvas.keyPressed(keyEvent("ShiftLeft", "Shift", false, false, false))
		canvas.keyPressed(keyEvent(each.code, each.key, false, false, false))
		if !state.Down(each.want) {
			test.Errorf("%s with Shift (%s, %q) does not hold %v", each.name, each.code, each.key, each.want)
		}
	}
}

// Where the browser tells the keyboard's layout (navigator.keyboard, in Chromium), a key is read
// by what it writes without Shift from the first press: the French - key, on the 6, writes "6"
// with Shift, which its place alone cannot tell from a Czech key, and the layout can.
func TestTheLayoutTellsWhatAShiftedKeyWritesWithoutShift(test *testing.T) {
	saved := js.Global().Call("eval", `Object.getOwnPropertyDescriptor(globalThis, "navigator")`)
	test.Cleanup(func() {
		js.Global().Get("Object").Call("defineProperty", js.Global(), "navigator", saved)
	})
	// node's navigator is a getter: it is replaced, not assigned
	js.Global().Call("eval", `Object.defineProperty(globalThis, "navigator", {configurable: true,
		value: {keyboard: {getLayoutMap: () => Promise.resolve(new Map([["Digit6", "-"], ["KeyA", "q"]]))}}});`)
	canvas, state := keyboardCanvas(test)
	read := make(chan struct{})
	canvas.readLayout(func() { close(read) })
	<-read
	canvas.keyPressed(keyEvent("ShiftLeft", "Shift", false, false, false))
	canvas.keyPressed(keyEvent("Digit6", "6", false, false, false))
	if !state.Down(input.KeyMinus) || state.Down(input.Key6) {
		test.Errorf("Shift and the French - key hold KeyMinus %v and Key6 %v, want KeyMinus alone",
			state.Down(input.KeyMinus), state.Down(input.Key6))
	}
}
