# backend/vulkan

```go
import "github.com/akrck02/go-renderer/backend/vulkan"
```

Package vulkan is the beginning of a Vulkan backend for the immediate-mode
Renderer contract. It will be built later: until then every function returns
NotImplemented.

### Constants and variables

```go
var (
	// Window will open a window drawn with the Vulkan immediate-mode renderer.
	Window = window.Unbuilt{NotImplemented: NotImplemented}
	// Renderer will draw the immediate-mode shapes (immediate.Renderer) with Vulkan.
	Renderer = Window
)
```

The Vulkan immediate-mode backend, not built yet: every method of its window and renderer returns NotImplemented.

```go
var NotImplemented = failure.Define("vulkan.not-implemented", "the Vulkan backend is not implemented yet")
```

NotImplemented is what every function of the Vulkan backend returns until it is built.

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
