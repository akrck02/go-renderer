# backend/webgpu

```go
import "github.com/akrck02/go-renderer/backend/webgpu"
```

Package webgpu is the beginning of a WebGPU backend for the immediate-mode
Renderer contract. It will be built later: until then every function returns
NotImplemented.

### Constants and variables

```go
var (
	// Window will open a window drawn with the WebGPU immediate-mode renderer.
	Window = window.Unbuilt{NotImplemented: NotImplemented}
	// Renderer will draw the immediate-mode shapes (immediate.Renderer) with WebGPU.
	Renderer = Window
)
```

The WebGPU immediate-mode backend, not built yet: every method of its window and renderer returns NotImplemented.

```go
var NotImplemented = failure.Define("webgpu.not-implemented", "the WebGPU backend is not implemented yet")
```

NotImplemented is what every function of the WebGPU backend returns until it is built.

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
