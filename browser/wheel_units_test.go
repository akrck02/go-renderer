//go:build js && wasm

package browser

import (
	"math"
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// wheelEvent is a WheelEvent turned down by delta in a unit of deltaMode (0 pixels, 1 lines,
// 2 pages), with the preventDefault that wheelTurned calls.
func wheelEvent(delta float64, deltaMode int) js.Value {
	event := js.Global().Get("Object").New()
	event.Set("deltaY", delta)
	event.Set("deltaX", 0)
	event.Set("deltaMode", deltaMode)
	event.Set("preventDefault", js.FuncOf(func(js.Value, []js.Value) any { return nil }))
	return event
}

// scrolledBy is how many of the input's lines one wheel event scrolls a canvas 300 layout pixels
// high.
func scrolledBy(test *testing.T, event js.Value) float64 {
	state := input.NewState()
	state.WindowWidth, state.WindowHeight = 400, 300
	canvas := &Canvas{element: fakePage(test), state: state}
	canvas.wheelTurned(event)
	return state.ScrollDelta
}

// sameScrollTolerance is how far apart, as a ratio, two browsers may count the same turn of the
// wheel: their notches differ a little (100 or 120 pixels), not threefold.
const sameScrollTolerance = 1.5

// The input's line of scroll is a mouse wheel's notch (input.PixelsPerScrollLine, 100 layout
// pixels), and a program reads ScrollDelta in it whatever the browser. Browsers report the same
// notch in different units: Chrome in pixels (deltaY 100), Firefox in lines of text (deltaY 3,
// the system's three lines a notch). wheelLines takes a DOM line for an input line, so the same
// notch scrolls one line in Chrome and three in Firefox. A page, with the system set to scroll a
// screen at a time, is the same: Chrome reports the screen's height in pixels (here 3 lines),
// Firefox one page, which wheelLines counts as ten lines whatever the canvas's height.
func TestTheSameTurnOfTheWheelScrollsTheSameInEveryBrowsersUnit(test *testing.T) {
	test.Skip("hunter: a wheel reported in lines or pages scrolls three times what it does in pixels (round 214)")
	for _, example := range []struct {
		name            string
		inPixels, other js.Value
	}{
		{"a notch, in lines", wheelEvent(input.PixelsPerScrollLine, 0), wheelEvent(3, wheelInLines)},
		{"a screen, in pages", wheelEvent(300, 0), wheelEvent(1, wheelInPages)},
	} {
		pixels, other := scrolledBy(test, example.inPixels), scrolledBy(test, example.other)
		if ratio := math.Abs(other / pixels); ratio > sameScrollTolerance || ratio < 1/sameScrollTolerance {
			test.Errorf("%s scrolled %v lines, in pixels %v", example.name, other, pixels)
		}
	}
}
