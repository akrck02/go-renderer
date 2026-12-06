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
// in pixels reports it as about the viewport's height too. So a page is counted by the window's
// height, not the canvas's: a canvas 300 high in a window 900 high scrolls 9 notches a page, not 3.
func TestAPageOfScrollIsTheWindowsNotTheCanvass(test *testing.T) {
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

// A page turned before the window or the canvas has a height still scrolls: it is counted as
// fallbackPageHeight, not as nothing.
func TestAPageOfScrollBeforeAnySizeIsNotLost(test *testing.T) {
	element := fakePage(test)
	saved := js.Global().Get("innerHeight")
	js.Global().Set("innerHeight", js.Undefined())
	test.Cleanup(func() { js.Global().Set("innerHeight", saved) })
	state := input.NewState()
	canvas := &Canvas{element: element, state: state}
	canvas.wheelTurned(wheelEvent(1, wheelInPages))
	if state.ScrollDelta >= 0 {
		test.Errorf("a page down with no size yet scrolled %v notches, want some down", state.ScrollDelta)
	}
}
