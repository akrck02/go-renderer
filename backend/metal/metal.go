package metal

import "github.com/akrck02/go-renderer/window"

// Window will open a window drawn with the Metal immediate-mode renderer, and Renderer will draw
// its shapes (immediate.Renderer). Until they are built, every method of both returns
// NotImplemented; Metal draws today through FlatWindow and SceneWindow.
var (
	Window   = window.Unbuilt{NotImplemented: NotImplemented}
	Renderer = Window
)
