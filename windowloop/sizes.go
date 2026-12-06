package windowloop

import (
	"weak"

	"github.com/go-gl/glfw/v3.4/glfw"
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

// watchedSizes are the sizes of the windows watchSizes watches. Only the main thread uses them,
// where GLFW's callbacks run.
var watchedSizes = map[windowKey]*windowSizes{}

// windowKey names a window in the windows' maps (watchedSizes, windowScales) without keeping it
// alive. Run forgets its window when its loop ends; a window whose input a program forwards
// itself, then destroys and lets go of, is collected, with the callbacks set on it and the input
// state they hold, and its entries are forgotten when the next window is watched.
type windowKey = weak.Pointer[glfw.Window]

// keyFor is a window's key in the windows' maps.
func keyFor(window *glfw.Window) windowKey { return weak.Make(window) }

// forgetCollectedWindows lets go of the sizes and scales of the windows collected since.
func forgetCollectedWindows() {
	for key := range watchedSizes {
		if key.Value() == nil {
			delete(watchedSizes, key)
		}
	}
	for key := range windowScales {
		if key.Value() == nil {
			delete(windowScales, key)
		}
	}
}

// watchSizes keeps a window's sizes, read again only after its size, framebuffer size or content
// scale callback: each runs the callback set before it, so a backend's (OpenGL's viewport) goes
// on working. A callback set after must call the one it replaces, as followResizing does. A
// window watched already is left as it is.
func watchSizes(window *glfw.Window) {
	if _, found := watchedSizes[keyFor(window)]; found {
		return
	}
	forgetCollectedWindows()
	sizes := &windowSizes{stale: true}
	watchedSizes[keyFor(window)] = sizes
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
	sizes, watched := watchedSizes[keyFor(window)]
	if watched && !sizes.stale {
		return *sizes
	}
	read := readSizes(window)
	if watched {
		*sizes = read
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
