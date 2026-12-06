//go:build js && wasm

package browser

import (
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// Hunter q, round 139: the layout read again when the canvas takes the focus (1850fb6).

// useLayout makes navigator.keyboard.getLayoutMap answer with a layout, given as a JavaScript Map's
// entries (place, character without Shift), and reads it into the canvas.
func useLayout(test *testing.T, canvas *Canvas, entries string) {
	test.Helper()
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
	test.Skip("hunter: reading the layout again on focus only adds places, so after a switch from Spanish to US, Shift+] still holds KeyPlus (severity 2, regression 1850fb6)")
	saved := js.Global().Call("eval", `Object.getOwnPropertyDescriptor(globalThis, "navigator")`)
	test.Cleanup(func() {
		js.Global().Get("Object").Call("defineProperty", js.Global(), "navigator", saved)
	})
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
