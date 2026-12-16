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
	Window   = window.Unbuilt{NotImplemented: NotImplemented}
	Renderer = Window
)
```

Window will open a window drawn with the Vulkan immediate-mode renderer, and Renderer will draw its shapes (immediate.Renderer).

```go
var NotImplemented = failure.Define("vulkan.not-implemented", "the Vulkan backend is not implemented yet")
```

NotImplemented is what every function of the Vulkan backend returns until it is built.

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
