package metal

import "github.com/akrck02/go-renderer/window"

// The Metal immediate-mode backend, not built yet: every method of its window and renderer
// returns NotImplemented. Metal draws today through FlatWindow and SceneWindow.
var (
	// Window will open a window drawn with the Metal immediate-mode renderer.
	Window = window.Unbuilt{NotImplemented: NotImplemented}
	// Renderer will draw the immediate-mode shapes (immediate.Renderer) with Metal.
	Renderer = Window
)
