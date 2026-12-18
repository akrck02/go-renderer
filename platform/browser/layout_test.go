//go:build js && wasm

package browser

import (
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// Where the browser tells the keyboard's layout (navigator.keyboard, in Chromium), a key is read
// by what it writes without Shift from the first press: the French - key, on the 6, writes "6"
// with Shift, which its place alone cannot tell from a Czech key, and the layout can.
func TestTheLayoutTellsWhatAShiftedKeyWritesWithoutShift(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	useLayout(test, canvas, `[["Digit6", "-"], ["KeyA", "q"]]`) // French
	canvas.keyPressed(keyEvent("ShiftLeft", "Shift", false, false, false))
	canvas.keyPressed(keyEvent("Digit6", "6", false, false, false))
	if !state.Down(input.KeyMinus) || state.Down(input.Key6) {
		test.Errorf("Shift and the French - key hold KeyMinus %v and Key6 %v, want KeyMinus alone",
			state.Down(input.KeyMinus), state.Down(input.Key6))
	}
}

// The desktop knows the keys where the US layout writes = and - only by the character they write
// (window/desktop, b069bdc): on a Spanish keyboard they write ¡ and ', which must not zoom a camera.
// Where the browser tells the layout, the page reads them so from the first press, with Shift or
// not, and a key there that writes + still zooms.
func TestTheUSEqualAndMinusPlacesFollowTheLayout(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	useLayout(test, canvas, `[["Equal", "¡"], ["Minus", "'"], ["BracketRight", "+"], ["Slash", "-"]]`) // Spanish
	canvas.keyPressed(keyEvent("ShiftLeft", "Shift", false, false, false))
	canvas.keyPressed(keyEvent("Equal", "¿", false, false, false))
	canvas.keyPressed(keyEvent("Minus", "?", false, false, false))
	if state.Down(input.KeyPlus) || state.Down(input.KeyMinus) {
		test.Errorf("Shift with the Spanish ¡ and ' keys holds KeyPlus %v and KeyMinus %v, want neither",
			state.Down(input.KeyPlus), state.Down(input.KeyMinus))
	}
	useLayout(test, canvas, `[["Equal", "="], ["Minus", "-"], ["BracketRight", "]"], ["Slash", "/"]]`) // US
	canvas.keyPressed(keyEvent("Minus", "_", false, false, false))
	if !state.Down(input.KeyMinus) {
		test.Error("Shift with the US - key, after a switch from Spanish, does not hold KeyMinus")
	}
}

// useLayout makes navigator.keyboard.getLayoutMap answer with a layout, given as a JavaScript Map's
// entries (place, character without Shift), and reads it into the canvas. node's navigator is a
// getter: it is replaced, not assigned, and put back when the test ends.
func useLayout(test *testing.T, canvas *Canvas, entries string) {
	test.Helper()
	saved := js.Global().Call("eval", `Object.getOwnPropertyDescriptor(globalThis, "navigator")`)
	test.Cleanup(func() {
		js.Global().Get("Object").Call("defineProperty", js.Global(), "navigator", saved)
	})
	js.Global().Call("eval", `Object.defineProperty(globalThis, "navigator", {configurable: true,
		value: {keyboard: {getLayoutMap: () => Promise.resolve(new Map(`+entries+`))}}});`)
	read := make(chan struct{})
	canvas.readLayout(func() { close(read) })
	<-read
}

// The canvas reads the layout again each time it takes the focus, because the person may have
// switched layouts meanwhile (a Spanish speaker writing in English). What the old layout said
// must go with it: on the US layout the key where the Spanish one has + is ], and Shift with it
// writes "}", which is ], not KeyPlus as on the Spanish layout.
func TestALayoutReadAgainForgetsWhatTheOldOneSaid(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	useLayout(test, canvas, `[["BracketRight", "+"], ["Slash", "-"], ["Equal", "¡"]]`)                 // Spanish
	useLayout(test, canvas, `[["BracketRight", "]"], ["Slash", "/"], ["Equal", "="], ["Minus", "-"]]`) // US
	canvas.keyPressed(keyEvent("ShiftLeft", "Shift", false, false, false))
	canvas.keyPressed(keyEvent("BracketRight", "}", false, false, false))
	if state.Down(input.KeyPlus) || !state.Down(input.KeyRightBracket) {
		test.Errorf("on the US layout Shift and ] hold KeyPlus %v and KeyRightBracket %v, want KeyRightBracket alone",
			state.Down(input.KeyPlus), state.Down(input.KeyRightBracket))
	}
}

// The page reads a shifted key by its place, unless it saw that place write + or - without Shift
// before. A person who holds Shift to zoom faster from the start presses the Spanish + key (where
// the US layout has ]) only with Shift: it writes "*", the page has never seen it write "+", and
// reads ]. The desktop reads the key by its unshifted character and zooms; the page must agree
// where the browser tells the layout. Elsewhere it cannot: the Belgian $ key, at the same place,
// writes "*" with Shift too (TestAShiftedKeyIsReadByWhatItWritesWithoutShift).
func TestTheSpanishPlusKeyFirstPressedWithShiftIsPlus(test *testing.T) {
	canvas, state := keyboardCanvas(test)
	useLayout(test, canvas, `[["BracketRight", "+"], ["Slash", "-"]]`) // Spanish
	canvas.keyPressed(keyEvent("ShiftLeft", "Shift", false, false, false))
	canvas.keyPressed(keyEvent("BracketRight", "*", false, false, false))
	if !state.Down(input.KeyPlus) || state.Down(input.KeyRightBracket) {
		test.Errorf("Shift and + hold KeyPlus %v and KeyRightBracket %v, want KeyPlus alone",
			state.Down(input.KeyPlus), state.Down(input.KeyRightBracket))
	}
}
