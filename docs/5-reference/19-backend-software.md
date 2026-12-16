# backend/software

```go
import "github.com/akrck02/go-renderer/backend/software"
```

Package software is the beginning of a software backend for the immediate-mode
Renderer contract. It will be built later: until then every function returns
NotImplemented.

### Constants and variables

```go
var (
	// Window will open a window drawn with the software immediate-mode renderer.
	Window = window.Unbuilt{NotImplemented: NotImplemented}
	// Renderer will draw the immediate-mode shapes (immediate.Renderer) with software.
	Renderer = Window
)
```

The software immediate-mode backend, not built yet: every method of its window and renderer returns NotImplemented.

```go
var NotImplemented = failure.Define("software.not-implemented", "the software backend is not implemented yet")
```

NotImplemented is what every function of the software backend returns until it is built.

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
