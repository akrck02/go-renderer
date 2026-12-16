package software

import "github.com/akrck02/go-renderer/window"

// Window will open a window drawn with the software immediate-mode renderer, and Renderer will draw
// its shapes (immediate.Renderer). Until they are built, every method of both returns
// NotImplemented.
var (
	Window   = window.Unbuilt{NotImplemented: NotImplemented}
	Renderer = Window
)
