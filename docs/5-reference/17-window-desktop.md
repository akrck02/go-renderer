# window/desktop

```go
import "github.com/akrck02/go-renderer/window/desktop"
```

Package desktop is the desktop's window, through GLFW, and its main loop for
any drawing backend (OpenGL, Metal). It handles the window's events, input,
drawing on demand and the fixed-step update clock. It also handles frames asked
for while the window is being resized, the pointer's shape and lock, and the
whole screen. A window that draws on demand and stays idle for three seconds
gives the memory the program no longer uses back to the system. A backend only
has to draw and show a frame.

### Functions

| Function | |
|---|---|
| `func ForwardInput(window *glfw.Window, state *input.State)` | ForwardInput sends GLFW keyboard, mouse, scroll and text events into an input.State, and gives it the system clipboard. |
| `func FramebufferSize(window *glfw.Window) (width, height int)` | FramebufferSize is the size in pixels of what is drawn in a window, without asking GLFW at every frame once the window's loop or input watches it (Run, ForwardInput). |
| `func OnMainThread() bool` | OnMainThread tells whether the calling thread is the process's main thread, the only one macOS delivers window events on. |
| `func Run(glfwWindow *glfw.Window, app *window.Application, clock *window.Clock, drawFrame func() error) error` | Run calls the application's update steps and drawFrame until the window closes or the application stops. |
| `func SetZoom(factor float64)` | SetZoom makes the program draw that many times larger than the screen's scale (1 for its own size), as a browser's zoom does: the window's size and the cursor reach the input state divided by it, so an interface laid out by them grows. |
| `func StartGLFW() error` | StartGLFW starts GLFW, which Wake can wake from then on. |
| `func StopGLFW()` | StopGLFW stops GLFW, closing what windows are left; Wake does nothing from then on. |
| `func UpdateSizes(window *glfw.Window, state *input.State)` | UpdateSizes copies the framebuffer and window sizes into the input state, the window's in layout pixels: divided by the scale the framebuffer does not carry, and by the zoom. |
| `func Wake()` | Wake makes a window that draws on demand draw a frame now: for a program whose data changes on another goroutine (a download finishing, a message arriving). |
| `func Zoom() float64` | Zoom is the zoom SetZoom gave, 1 by default. |

### Constants and variables

```go
var NotOnMainThread = failure.Define("windowloop.not-on-main-thread",
```

### CursorLock

CursorLock captures the pointer while the application asks (input.State's LockCursor), for a camera turned by the mouse, and releases it when it asks no more.

```go
type CursorLock struct {
	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func (lock *CursorLock) Apply(window *glfw.Window, state *input.State)` | Apply captures or releases the pointer when the application's request changed. |

### CursorShapes

CursorShapes shows the pointer shape the application asks for, creating each system cursor once.

```go
type CursorShapes struct {
	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func (shapes *CursorShapes) Apply(window *glfw.Window, state *input.State)` | Apply shows the pointer shape the state asks for, if it is not already shown. |

### Fullscreen

Fullscreen puts a window on the whole screen when the application asks (input.State's SetFullscreen), and back in its place and at its size when it asks no more.

```go
type Fullscreen struct {
	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func (fullscreen *Fullscreen) Apply(window *glfw.Window, state *input.State)` | Apply follows the application's request, when it changed. |
| `func (fullscreen *Fullscreen) KeepDrawing(state *input.State, now time.Time)` | KeepDrawing asks for frames while the window settles into its new size: Wayland does not always send a size event, and a window that draws on demand would sleep on the old one. |

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
