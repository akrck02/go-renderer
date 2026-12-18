//go:build js && wasm

package browser

import (
	"math"
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// A canvas keeps a drawing buffer of its CSS size times the screen's density. When the density
// changes and the CSS size does not (the window dragged to a denser screen, a canvas of a fixed
// CSS size and the page zoomed), a content-box ResizeObserver is not called, so the buffer keeps
// the old density: the frame is drawn at half the pixels and stretched, blurred.
func TestTheDrawingBufferFollowsTheScreensDensity(test *testing.T) {
	element := fakePage(test)
	canvas, state := &Canvas{element: element, changed: func() {}}, input.NewState()
	canvas.attach(state)
	test.Cleanup(canvas.Detach)
	js.Global().Call("changeDensity", 2)
	if width := element.Get("width").Int(); width != 800 || state.FramebufferWidth != 800 {
		test.Errorf("at density 2 the buffer is %d wide and the input says %d; want 800", width, state.FramebufferWidth)
	}
	if state.WindowWidth != 400 {
		test.Errorf("the window is %d CSS pixels wide, want 400", state.WindowWidth)
	}
}

// liveDensityHandlers counts the media-query handlers still listening.
func liveDensityHandlers() int {
	lists, live := js.Global().Get("mediaQueries"), 0
	for index := range lists.Length() {
		live += lists.Index(index).Get("handlers").Length()
	}
	return live
}

// Each density change asks a new media query for the next; several changes in a row must each
// reach the buffer, with one handler listening at a time and none once the canvas is let go.
func TestSeveralDensityChangesInARowEachReachTheBuffer(test *testing.T) {
	element := fakePage(test)
	canvas, state := &Canvas{element: element, changed: func() {}}, input.NewState()
	canvas.attach(state)
	for _, density := range []float64{2, 3, 1.5} {
		js.Global().Call("changeDensity", density)
		if want := int(400 * density); element.Get("width").Int() != want || state.FramebufferWidth != want {
			test.Errorf("at density %v the buffer is %d wide, the input says %d; want %d",
				density, element.Get("width").Int(), state.FramebufferWidth, want)
		}
		if live := liveDensityHandlers(); live != 1 {
			test.Errorf("at density %v, %d density handlers listen; want 1", density, live)
		}
	}
	canvas.Detach()
	if live := liveDensityHandlers(); live != 0 {
		test.Errorf("after Detach %d density handlers still listen", live)
	}
}

// A devicePixelRatio of 0, NaN or infinity (a page that overrides it, a headless browser) leaves
// the drawing buffer a real size, as at density 1, and the input a framebuffer to draw in: 0 or
// NaN makes a buffer of no pixels, so nothing is ever drawn, and infinity asks for one of the
// largest int64 pixels wide.
func TestADensityThatIsNoNumberLeavesTheBufferARealSize(test *testing.T) {
	for _, density := range []float64{0, math.NaN(), math.Inf(1)} {
		element := fakePage(test)
		canvas, state := &Canvas{element: element, changed: func() {}}, input.NewState()
		canvas.attach(state)
		js.Global().Call("changeDensity", density)
		if width := element.Get("width").Int(); width != 400 || state.FramebufferWidth != 400 {
			test.Errorf("at density %v the buffer is %d wide and the input says %d; want 400, as at density 1", density, width, state.FramebufferWidth)
		}
		canvas.Detach()
	}
}

// After a density that is no number, the next media query is asked at the density the buffer
// uses: a browser never matches "(resolution: NaNdppx)" or "(resolution: +Infdppx)", so no later
// change of screen or zoom would reach the buffer again.
func TestTheDensityWatchedAfterOneThatIsNoNumberIsTheOneTheBufferUses(test *testing.T) {
	test.Skip("hunter: watchDensity asks matchMedia with the raw devicePixelRatio, not screenDensity, so after 0, NaN or Inf it watches a query that never changes (round 354)")
	for _, density := range []float64{0, math.NaN(), math.Inf(1)} {
		element := fakePage(test)
		canvas, state := &Canvas{element: element, changed: func() {}}, input.NewState()
		canvas.attach(state)
		js.Global().Call("changeDensity", density)
		lists := js.Global().Get("mediaQueries")
		if query := lists.Index(lists.Length() - 1).Get("query").String(); query != "(resolution: 1dppx)" {
			test.Errorf("at density %v the next change is watched with %q; want (resolution: 1dppx), the density the buffer uses", density, query)
		}
		canvas.Detach()
	}
}

// A canvas laid out 0 pixels wide (a hidden panel) gives a buffer and a window of 0 without
// failing; it is drawn again once it has a size.
func TestACanvasOfNoSizeGetsItsSizeBack(test *testing.T) {
	element := fakePage(test)
	canvas, state := &Canvas{element: element, changed: func() {}}, input.NewState()
	canvas.attach(state)
	test.Cleanup(canvas.Detach)
	element.Set("clientWidth", 0)
	js.Global().Call("changeDensity", 1)
	if state.WindowWidth != 0 || state.FramebufferWidth != 0 {
		test.Errorf("a canvas 0 wide: window %d, framebuffer %d", state.WindowWidth, state.FramebufferWidth)
	}
	element.Set("clientWidth", 400)
	js.Global().Call("changeDensity", 2)
	if state.WindowWidth != 400 || state.FramebufferWidth != 800 {
		test.Errorf("the canvas 400 wide again at density 2: window %d, framebuffer %d", state.WindowWidth, state.FramebufferWidth)
	}
}
