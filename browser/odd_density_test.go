//go:build js && wasm

package browser

import (
	"math"
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// Hunter q, round 91: densities a page or a browser may report that are no density.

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
