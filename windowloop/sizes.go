package windowloop

import (
	"math"
	"weak"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/input"
)

// windowSizes are a window's sizes as GLFW last gave them. GLFW's getters return their numbers
// through C, which costs the Go heap an allocation for each, and the loop asks for the sizes at
// every frame: so they are read once, and again only after GLFW says they changed.
type windowSizes struct {
	framebufferWidth, framebufferHeight int     // in the framebuffer's pixels
	width, height                       int     // in the window system's units
	contentScale                        float32 // the screen's scale (GetContentScale's horizontal)
	stale                               bool    // GLFW said a size changed since they were read
}

// keptWindow is what the package keeps of a window: its sizes, once its loop or its input watches
// them, and its scale, once UpdateSizes has given its sizes to an input state.
type keptWindow struct {
	sizes   windowSizes
	watched bool // watchSizes keeps sizes, read again when stale
	scale   windowScale
	scaled  bool // UpdateSizes has set scale
}

// keptWindows are the windows the package keeps something of. Only the main thread uses them,
// where GLFW's callbacks run.
var keptWindows = map[windowKey]*keptWindow{}

// windowKey names a window in keptWindows without keeping it
// alive. Run forgets its window when its loop ends; a window whose input a program forwards
// itself, then destroys and lets go of, is collected, with the callbacks set on it and the input
// state they hold, and its entries are forgotten when the next window is watched.
type windowKey = weak.Pointer[glfw.Window]

// keyFor is a window's key in keptWindows.
func keyFor(window *glfw.Window) windowKey { return weak.Make(window) }

// keptOf is what the package keeps of a window, made the first time it is asked for.
func keptOf(window *glfw.Window) *keptWindow {
	kept := keptWindows[keyFor(window)]
	if kept == nil {
		kept = &keptWindow{}
		keptWindows[keyFor(window)] = kept
	}
	return kept
}

// forgetWindow lets go of a window's sizes and scale, once its loop has ended.
func forgetWindow(window *glfw.Window) { delete(keptWindows, keyFor(window)) }

// forgetCollectedWindows lets go of the sizes and scales of the windows collected since.
func forgetCollectedWindows() {
	for key := range keptWindows {
		if key.Value() == nil {
			delete(keptWindows, key)
		}
	}
}

// watchSizes keeps a window's sizes, read again only after its size, framebuffer size or content
// scale callback: each runs the callback set before it, so a backend's (OpenGL's viewport) goes
// on working. A callback set after must call the one it replaces, as followResizing does. A
// window watched already is left as it is.
func watchSizes(window *glfw.Window) {
	if kept, found := keptWindows[keyFor(window)]; found && kept.watched {
		return
	}
	forgetCollectedWindows()
	kept := keptOf(window)
	kept.watched, kept.sizes.stale = true, true
	sizes := &kept.sizes
	var previousSize glfw.SizeCallback
	var previousFramebuffer glfw.FramebufferSizeCallback
	var previousScale glfw.ContentScaleCallback
	previousSize = window.SetSizeCallback(func(resized *glfw.Window, width, height int) {
		sizes.stale = true
		if previousSize != nil {
			previousSize(resized, width, height)
		}
	})
	previousFramebuffer = window.SetFramebufferSizeCallback(func(resized *glfw.Window, width, height int) {
		sizes.stale = true
		if previousFramebuffer != nil {
			previousFramebuffer(resized, width, height)
		}
	})
	previousScale = window.SetContentScaleCallback(func(scaled *glfw.Window, x, y float32) {
		sizes.stale = true // first, so a callback before it that reads the sizes reads the new ones
		if previousScale != nil {
			previousScale(scaled, x, y)
		}
	})
}

// sizesOf returns a window's sizes: the kept ones of a watched window, read again when stale,
// and a window not watched read from GLFW each time.
func sizesOf(window *glfw.Window) windowSizes {
	kept, found := keptWindows[keyFor(window)]
	watched := found && kept.watched
	if watched && !kept.sizes.stale {
		return kept.sizes
	}
	read := readSizes(window)
	if watched {
		kept.sizes = read
	}
	return read
}

// readSizes asks GLFW for a window's sizes.
func readSizes(window *glfw.Window) windowSizes {
	var sizes windowSizes
	sizes.framebufferWidth, sizes.framebufferHeight = window.GetFramebufferSize()
	sizes.width, sizes.height = window.GetSize()
	sizes.contentScale, _ = window.GetContentScale()
	return sizes
}

// FramebufferSize is the size in pixels of what is drawn in a window, without asking GLFW at
// every frame once the window's loop or input watches it (Run, ForwardInput).
func FramebufferSize(window *glfw.Window) (width, height int) {
	sizes := sizesOf(window)
	return sizes.framebufferWidth, sizes.framebufferHeight
}

// On macOS and Wayland a window on a dense screen is measured in points, and its framebuffer has
// more pixels than the window has points: the framebuffer carries the screen's scale. On X11 (and
// Windows) a window is measured in pixels, framebuffer and window match, and the scale is only in
// the window's content scale (Xft.dpi on X11). An interface laid out by the window's size would then
// be drawn at half size on a screen of twice the density. So the window's size and the cursor are
// given in layout pixels: divided by the scale the framebuffer does not carry.

// smallestZoom is the smallest zoom SetZoom gives: a hundred times smaller than the screen's
// scale. A window's side in layout pixels is its side divided by the zoom, so a much smaller one
// (1e-20) no longer fits an int and the interface would be laid out in a window of negative width;
// at a hundredth a 20,000-pixel window is 2,000,000 layout pixels, which fits even a 32-bit int.
const smallestZoom = 0.01

// zoom is how much larger than the screen's scale the program draws, 1 unless SetZoom changed it.
// Only the main thread uses it.
var zoom = 1.0

// SetZoom makes the program draw that many times larger than the screen's scale (1 for its own
// size), as a browser's zoom does: the window's size and the cursor reach the input state divided
// by it, so an interface laid out by them grows. The next frame comes at once with the new size.
// Call it on the main thread, from an update step. A zoom of 0 or less, NaN or infinity is
// refused; one below smallestZoom is taken as smallestZoom.
func SetZoom(factor float64) {
	if factor <= 0 || math.IsNaN(factor) || math.IsInf(factor, 1) {
		return
	}
	factor = max(factor, smallestZoom)
	if factor == zoom {
		return
	}
	zoom = factor
	Wake()
}

// Zoom is the zoom SetZoom gave, 1 by default.
func Zoom() float64 { return zoom }

// windowScale is how a window's sizes and cursor reach the input state, as UpdateSizes last
// gave them: what they were divided by.
type windowScale struct {
	missing      float64 // the scale the window's framebuffer does not carry (see missingScale)
	zoom         float64 // the zoom its sizes were given with
	cursorShrink float64 // what its cursor's position was last divided by: the pointer can move
	// between a zoom change and UpdateSizes, and then its position is in the new layout pixels
}

// missingScaleOf is the scale a window's framebuffer does not carry, as UpdateSizes last found it.
func missingScaleOf(window *glfw.Window) float64 {
	if kept, found := keptWindows[keyFor(window)]; found && kept.scaled {
		return kept.scale.missing
	}
	return 1
}

// zoomChanged tells whether SetZoom changed the zoom since a window's sizes were last given.
func zoomChanged(window *glfw.Window) bool {
	kept, found := keptWindows[keyFor(window)]
	return found && kept.scaled && kept.scale.zoom != zoom
}

// missingScale is how much of the screen's content scale a window's framebuffer does not carry:
// 2 for a window on X11 on a screen of twice the density; 1 where the framebuffer has the scale's
// pixels already (macOS, Wayland), or where the screen is not scaled.
func missingScale(framebufferWidth, windowWidth int, contentScale float32) float64 {
	if framebufferWidth <= 0 || windowWidth <= 0 {
		return 1
	}
	carried := float64(framebufferWidth) / float64(windowWidth)
	return max(float64(contentScale)/carried, 1)
}

// UpdateSizes copies the framebuffer and window sizes into the input state, the window's in layout
// pixels: divided by the scale the framebuffer does not carry, and by the zoom.
func UpdateSizes(window *glfw.Window, state *input.State) {
	sizes := sizesOf(window)
	state.FramebufferWidth, state.FramebufferHeight = sizes.framebufferWidth, sizes.framebufferHeight
	width, height := sizes.width, sizes.height
	missing := missingScale(state.FramebufferWidth, width, sizes.contentScale)
	shrink := missing * zoom
	state.WindowWidth = int(math.Round(float64(width) / shrink))
	state.WindowHeight = int(math.Round(float64(height) / shrink))
	kept := keptOf(window)
	if !kept.scaled {
		kept.scale, kept.scaled = windowScale{missing: missing, zoom: zoom, cursorShrink: shrink}, true
		return
	}
	cursorShrink := kept.scale.cursorShrink
	kept.scale = windowScale{missing: missing, zoom: zoom, cursorShrink: shrink}
	if shrink != cursorShrink {
		// the pointer has not moved, but the layout pixels have: until it moves, GLFW says nothing
		state.CursorX *= cursorShrink / shrink
		state.CursorY *= cursorShrink / shrink
	}
}
