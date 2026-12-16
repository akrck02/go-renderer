package software

import "github.com/akrck02/go-renderer/window"

// The software immediate-mode backend, not built yet: every method of its window and renderer
// returns NotImplemented.
var (
	// Window will open a window drawn with the software immediate-mode renderer.
	Window = window.Unbuilt{NotImplemented: NotImplemented}
	// Renderer will draw the immediate-mode shapes (immediate.Renderer) with software.
	Renderer = Window
)
