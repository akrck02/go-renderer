//go:build js && wasm

package browser

import (
	"math"
	"strconv"
	"syscall/js"
)

// observeSize keeps the drawing buffer the canvas's size on screen times the screen's density.
func (canvas *Canvas) observeSize() {
	resized := js.FuncOf(func(js.Value, []js.Value) any {
		canvas.updateSize()
		canvas.changed()
		return nil
	})
	observer := js.Global().Get("ResizeObserver").New(resized)
	observer.Call("observe", canvas.element)
	canvas.detaches = append(canvas.detaches, func() {
		observer.Call("disconnect")
		resized.Release()
	})
}

// watchDensity keeps the drawing buffer at the screen's density when only the density changes (the
// window dragged to a denser screen, a canvas of a fixed CSS size and the page zoomed): the
// ResizeObserver is not called then. A media query matches the density of the moment, so each
// change asks a new one for the next.
func (canvas *Canvas) watchDensity() {
	var query js.Value
	var densityChanged js.Func
	watch := func() {
		// the density the buffer uses: a browser never matches "(resolution: NaNdppx)", so a raw
		// ratio that is no number would stop the watch for good
		query = js.Global().Call("matchMedia", "(resolution: "+strconv.FormatFloat(screenDensity(), 'g', -1, 64)+"dppx)")
		query.Call("addEventListener", "change", densityChanged)
	}
	densityChanged = js.FuncOf(func(js.Value, []js.Value) any {
		query.Call("removeEventListener", "change", densityChanged)
		watch()
		canvas.updateSize()
		canvas.changed()
		return nil
	})
	watch()
	canvas.detaches = append(canvas.detaches, func() {
		query.Call("removeEventListener", "change", densityChanged)
		densityChanged.Release()
	})
}

// screenDensity is the page's devicePixelRatio: device pixels per CSS pixel. One that is not a
// finite positive number (a browser or a test that sets it so) counts as 1: multiplied as it is,
// 0 or NaN made the buffer 0 wide, and Inf made it 9.2e18 wide.
func screenDensity() float64 {
	density := js.Global().Get("devicePixelRatio").Float()
	if !(density > 0) || math.IsInf(density, 1) {
		return 1
	}
	return density
}

// updateSize sets the canvas's buffer to its size on screen in device pixels and tells the input:
// the cursor is in CSS pixels (the window size), the frame in device pixels (the framebuffer).
func (canvas *Canvas) updateSize() {
	density := screenDensity()
	width := canvas.element.Get("clientWidth").Int()
	height := canvas.element.Get("clientHeight").Int()
	framebufferWidth := int(math.Round(float64(width) * density))
	framebufferHeight := int(math.Round(float64(height) * density))
	if canvas.element.Get("width").Int() != framebufferWidth || canvas.element.Get("height").Int() != framebufferHeight {
		canvas.element.Set("width", framebufferWidth)
		canvas.element.Set("height", framebufferHeight)
	}
	canvas.state.WindowWidth, canvas.state.WindowHeight = width, height
	canvas.state.FramebufferWidth, canvas.state.FramebufferHeight = framebufferWidth, framebufferHeight
}
