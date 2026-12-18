package webgpu

import "github.com/akrck02/go-renderer/window"

// The WebGPU immediate-mode backend, not built yet: every method of its window and renderer
// returns NotImplemented.
var (
	// Window will open a window drawn with the WebGPU immediate-mode renderer.
	Window = window.Unbuilt{NotImplemented: NotImplemented}
	// Renderer will draw the immediate-mode shapes (immediate.Renderer) with WebGPU.
	Renderer = Window
)
