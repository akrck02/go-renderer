//go:build js && wasm

package browser

import (
	"math"
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// windowHeight is the browser window's height in layout pixels in pageOfAWindowScrolls: three
// times the fake page's canvas, as a canvas set into a page with more around it is.
const windowHeight = 900

// UI Events defines DOM_DELTA_PAGE as "a single screen or a demarcated page": a page of scroll is
// the screen's, the window's viewport, whatever element the pointer is over; a browser counting
// in pixels reports it as about the viewport's height too. wheelLines counts a page as the
// canvas's height (WindowHeight), so a canvas smaller than its window scrolls a page as a share of
// what the browser scrolls a page by: a canvas 300 high in a window 900 high, 3 notches for 9.
// It is the same only when the canvas fills the window.
func TestAPageOfScrollIsTheWindowsNotTheCanvass(test *testing.T) {
	test.Skip("hunter: a page of wheel scroll counts the canvas's height, not the window's (round 217)")
	element := fakePage(test)
	saved := js.Global().Get("innerHeight")
	js.Global().Set("innerHeight", windowHeight)
	test.Cleanup(func() { js.Global().Set("innerHeight", saved) })
	state := input.NewState()
	state.WindowWidth, state.WindowHeight = 400, 300
	canvas := &Canvas{element: element, state: state}
	canvas.wheelTurned(wheelEvent(1, wheelInPages))
	want := -float64(windowHeight) / input.PixelsPerScrollLine
	if ratio := state.ScrollDelta / want; math.Abs(ratio-1) > 0.5 {
		test.Errorf("a page down in a window %d high scrolled %v notches; a page of it is %v", windowHeight, state.ScrollDelta, want)
	}
}
