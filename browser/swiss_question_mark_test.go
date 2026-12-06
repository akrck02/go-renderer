//go:build js && wasm

package browser

import (
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// Hunter q, round 139: shiftedPartners on layouts it did not list (1850fb6).

// On the Swiss German and Swiss French layouts the key where the US layout has - writes "'", and
// "?" with Shift; on the Turkish Q layout it writes "*", and "?" with Shift. None of them writes
// "+" there, and the desktop reads that key by place, as KeyMinus. Typing a question mark must
// not zoom the camera in: "Minus ?" is not the Nordic layouts' alone.
func TestAQuestionMarkOnASwissKeyboardIsNotPlus(test *testing.T) {
	test.Skip("hunter: on Swiss and Turkish Q layouts Shift with the key at Minus writes \"?\", which shiftedPartners reads as the Nordic +, so typing ? zooms in (severity 2, regression 1850fb6)")
	canvas, state := keyboardCanvas(test)
	canvas.keyPressed(keyEvent("ShiftLeft", "Shift", false, false, false))
	canvas.keyPressed(keyEvent("Minus", "?", false, false, false))
	if state.Down(input.KeyPlus) {
		test.Error("Shift+' on a Swiss keyboard (a question mark) holds KeyPlus")
	}
}
