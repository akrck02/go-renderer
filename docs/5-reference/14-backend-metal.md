# backend/metal

```go
import "github.com/akrck02/go-renderer/backend/metal"
```

> Shown as built with `GOOS=darwin`. On other systems the package builds as a stub whose windows return `metal.unavailable`.

### Constants and variables

```go
var (
	// Unavailable is Metal unable to start on this computer: no Metal device, shaders that do not
	// compile, or a system other than macOS. A program can fall back to OpenGL.
	Unavailable = failure.Define("metal.unavailable", "Metal cannot start on this computer")
	// ShaderNotCompiled is a Metal shader the device would not compile.
	ShaderNotCompiled = failure.Define("metal.shader-not-compiled", "Metal could not compile a shader")
	// WindowNotOpened is a window GLFW could not open: no display, or GLFW would not start.
	WindowNotOpened = failure.Define("metal.window-not-opened", "the window could not be opened")
	// FrameNotSaved is a captured frame that could not be written to its file.
	FrameNotSaved = failure.Define("metal.frame-not-saved", "the frame could not be saved")
	// NothingCaptured is a capture to a picture that drew nothing.
	NothingCaptured = failure.Define("metal.nothing-captured", "the capture drew nothing")
	// NotImplemented is what the immediate-mode Window and Renderer return until they are built.
	NotImplemented = failure.Define("metal.not-implemented", "the Metal immediate-mode renderer is not implemented yet")
)
```

Codes of the errors the Metal renderers return.

### FlatRenderer

FlatRenderer draws a 2D draw list on a plain background through Metal: the window of an application that is only an interface. It shares the OpenGL path's painter, so both draw the same quads of the same atlas; here each quad is one 52-byte instance and a frame is one draw call, or one more around each snapshot of a frosted layer. Create and use it on the main thread.

```go
type FlatRenderer struct {
	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func NewFlatRenderer(window *glfw.Window, vsync bool, fonts overlay.Fonts) (*FlatRenderer, error)` | NewFlatRenderer puts a Metal layer in a window made with no OpenGL context (glfw.ClientAPI = glfw.NoAPI) and prepares the shaders and atlas. |
| `func (renderer *FlatRenderer) Close()` | Close lets go of the layer's GPU resources. |
| `func (renderer *FlatRenderer) Draw(list *draw2d.List, background draw2d.Color, width, height int, scale float32)` | Draw clears the window (width × height framebuffer pixels) to the background colour, paints the list and shows the frame. |

### FlatWindow

FlatWindow runs an application that only draws flat shapes (an interface) through Metal, with the same loop as the OpenGL backend: drawing on demand, the fixed-step clock, the resize follower. The application's Draw callback paints with Renderer.

```go
type FlatWindow struct {
	// Fonts are what text is drawn with; the zero value is the default fonts.
	Fonts overlay.Fonts

	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func (flat *FlatWindow) Renderer() *FlatRenderer` | Renderer is the window's renderer, for the application's Draw callback. |
| `func (flat *FlatWindow) Run(app *window.Application) error` | Run opens the window and runs the application until it closes; a Headless application draws one frame into its CapturePath instead. |

### FrameStatistics

FrameStatistics describes a frame drawn: its draw calls, triangles and instances, the time it took on the processor and, with Profiling, on the GPU.

```go
type FrameStatistics = sceneplan.FrameStatistics
```

### PassTimes

PassTimes are the GPU's time on each pass of a frame, measured when Profiling is on. Metal measures the frame as a whole, counted in Scene.

```go
type PassTimes = sceneplan.PassTimes
```

### Renderer

Renderer will draw the immediate-mode shapes (immediate.Renderer) with Metal. Until it is built, every method returns NotImplemented.

```go
type Renderer struct{}
```

| Function or method | |
|---|---|
| `func (Renderer) RenderImage(space graphics.CoordinateSpace, bytes []byte, centre graphics.Vector, width float32, height float32, shader *string) error` | RenderImage returns NotImplemented. |
| `func (Renderer) RenderModel(space graphics.CoordinateSpace, model *immediate.Model, shader *string) error` | RenderModel returns NotImplemented. |
| `func (Renderer) RenderObject(space graphics.CoordinateSpace, vertices []graphics.Vector, shader *string) error` | RenderObject returns NotImplemented. |
| `func (Renderer) RenderPolygon(space graphics.CoordinateSpace, coordinates []graphics.Vector, shader *string, fill bool) error` | RenderPolygon returns NotImplemented. |
| `func (Renderer) RenderRectangle(space graphics.CoordinateSpace, centre graphics.Vector, width float32, height float32, shader *string, fill bool) error` | RenderRectangle returns NotImplemented. |
| `func (Renderer) RenderTriangle(space graphics.CoordinateSpace, coordinates []graphics.Vector, shader *string, fill bool) error` | RenderTriangle returns NotImplemented. |
| `func (Renderer) SetMatrices(projection, view, model graphics.Matrix)` | SetMatrices does nothing yet: it has no error to return. |

### SceneRenderer

SceneRenderer draws a scene.Scene through Metal: the same frame as the OpenGL scene renderer (sceneplan decides what to draw; the shaders are a faithful translation), with its sky, water, shadows, levels of detail, instancing and overlay. Meshes and instances are uploaded once and kept on the GPU, again only when they change. Create and use it on the main thread.

```go
type SceneRenderer struct {
	Shadows    ShadowSettings
	Profiling  bool            // measure the GPU time of each frame (waits for the GPU every frame)
	Statistics FrameStatistics // the last frame drawn
	// OverlayScale is how many framebuffer pixels make one pixel of the overlay (labels, header,
	// notices): 2 on a high-density screen, so they keep their size; 0 = 1.
	OverlayScale float32

	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func NewSceneRenderer(window *glfw.Window, vsync bool, fonts overlay.Fonts) (*SceneRenderer, error)` | NewSceneRenderer puts a Metal layer in a window made with no OpenGL context and prepares the shaders, the shadow and seabed maps; the overlay's text is drawn in fonts (overlay.Fonts{} for the default ones). |
| `func (renderer *SceneRenderer) Close()` | Close lets go of the renderer's GPU objects. |
| `func (renderer *SceneRenderer) Draw(world *scene.Scene, camera camera.Lens, width, height int, seconds float64)` | Draw renders the scene from the camera into the window (width × height framebuffer pixels), then its overlay on top, and shows the frame. |

### SceneWindow

SceneWindow runs an application that draws a 3D scene through Metal (the viewer, for one), with the same loop as the OpenGL backend. The application's Draw callback draws with Renderer.

```go
type SceneWindow struct {
	// Fonts are what the overlay's text is drawn with; the zero value is the default fonts.
	Fonts overlay.Fonts

	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func (scene *SceneWindow) Renderer() *SceneRenderer` | Renderer is the window's renderer, for the application's Draw callback. |
| `func (scene *SceneWindow) Run(app *window.Application) error` | Run opens the window and runs the application until it closes; a Headless application draws one frame into its CapturePath instead. |

### ShadowSettings

ShadowSettings controls the sun's shadows: whether they are drawn, and the shadow map's resolution in texels per side (0 for 4096), as in the OpenGL backend. It names sceneplan's type, which a program outside this module cannot import.

```go
type ShadowSettings = sceneplan.ShadowSettings
```

| Function or method | |
|---|---|
| `func DefaultShadowSettings() ShadowSettings` | DefaultShadowSettings turns shadows on, with a map of 4096 texels per side. |

### Window

Window will open a window drawn with the Metal immediate-mode renderer. Until it is built, every method returns NotImplemented.

```go
type Window struct{}
```

| Function or method | |
|---|---|
| `func (*Window) Draw(app *window.Application) error` | Draw returns NotImplemented. |
| `func (*Window) Run(app *window.Application) error` | Run returns NotImplemented. |

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
