package vulkan

import "github.com/akrck02/go-renderer/window"

// The Vulkan immediate-mode backend, not built yet: every method of its window and renderer
// returns NotImplemented.
var (
	// Window will open a window drawn with the Vulkan immediate-mode renderer.
	Window = window.Unbuilt{NotImplemented: NotImplemented}
	// Renderer will draw the immediate-mode shapes (immediate.Renderer) with Vulkan.
	Renderer = Window
)
