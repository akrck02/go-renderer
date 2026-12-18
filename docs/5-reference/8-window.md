# window

```go
import "github.com/akrck02/go-renderer/window"
```

Package window describes a program that draws in a window. Options is what the
window is, Callbacks what the program does every frame, and Application what
the two share while it runs. A backend (opengl.Window, metal.FlatWindow and
metal.SceneWindow, the Android and browser loops) opens the window and drives
the application.

It also holds the parts of every window's main loop that do not depend on a
window system:

  - Clock, the fixed-step update clock, and the update step itself;
  - SettleForCapture, the frames drawn before a capture until the picture stops
    moving;
  - Clock.Frame, which runs a frame: its steps, then its painting when one is
    wanted.

The desktop's loop (window/desktop, over GLFW), the browser's (over a canvas)
and Android's share them. So an application advances the same way everywhere.

### Functions

| Function | |
|---|---|
| `func FollowedAtOnce(drawsOnDemand, hadInput bool) bool` | FollowedAtOnce tells whether a frame is followed by another at once, whatever the program asked for: every frame of a program that draws continuously, and a frame that had input in one that draws on demand, so what depends on where things were just laid out (the look of the control under the pointer) catches up. |
| `func RunUpdateStep(app *Application, step float64) error` | RunUpdateStep calls the application update once and clears the per-step input deltas. |
| `func SettleForCapture(app *Application, drawFrame func() error) error` | SettleForCapture draws the frames a Headless application shows before its capture: settlingFrames of them, then more while the program still moves (settle). |

### Constants and variables

```go
const DefaultCapturePath = "frame.png"
```

DefaultCapturePath is where a Headless application saves its frame when CapturePath is empty.

### Application

Application is a program running in a window: its Options and Callbacks, and what the backend and the program share while it runs.

```go
type Application struct {
	Options
	Callbacks
	// Input, when not nil, is filled by the backend every frame (keyboard, mouse, touches, pads).
	Input *input.State
	// Renderer draws immediate-mode shapes; the backend fills it.
	Renderer immediate.Renderer
	// Camera is where the immediate-mode shapes are seen from.
	Camera viewpoint.Lens
	// Stop, when set by Update or Draw, ends the application after the current frame.
	Stop bool
	// ModelMatrix, ViewMatrix and ProjectionMatrix are the immediate-mode matrices: the backend
	// sets the view and projection from Camera each frame, and the model matrix starts as the
	// identity.
	ModelMatrix      graphics.Matrix
	ViewMatrix       graphics.Matrix
	ProjectionMatrix graphics.Matrix
}
```

### Backend

Backend opens a window (or a hidden one, for a Headless application) and drives an Application in it: opengl.Window, and the backends not built yet (Unbuilt).

```go
type Backend interface {
	// Run opens the window and runs the application until it closes or sets Stop.
	Run(app *Application) error
	// Draw draws one frame of the application.
	Draw(app *Application) error
}
```

### Callbacks

Callbacks are what the program does every frame. Each may be nil.

```go
type Callbacks struct {
	// Update runs at a fixed time step (Options.FixedStepSeconds) before drawing: where
	// simulations and camera controllers advance. stepSeconds is always that step.
	Update func(app *Application, stepSeconds float64) error
	// Draw draws a frame.
	Draw func(app *Application) error
	// Unchanged, when set, is asked before each frame is drawn: true means the frame would look
	// exactly like the last one shown, and the backend skips drawing and presenting it. An
	// interface answers by comparing its draw list's fingerprint (draw2d.List.Fingerprint), so a
	// pointer moving over still parts of a window costs an update step and nothing more.
	Unchanged func(app *Application) bool
}
```

### Clock

Clock runs Application.Update at a fixed time step, independent of the frame rate, so that simulations advance the same way on fast and slow machines. A loop runs each frame through Frame, which keeps its rules for frames on demand, drags and resizes in one place. Step and SleepUntilNextStep are all a loop reads of it.

```go
type Clock struct {
	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func NewClock(step float64) *Clock` | NewClock makes a clock of step seconds (1/60 when it is 0 or less, or not a finite number). |
| `func (clock *Clock) Frame(app *Application, surface Surface, paint func() error) (stepped, painted bool, err error)` | Frame runs one frame of a loop by the clock: the update steps due, then paint when the frame is wanted, and a look at what the drawing asked for, so a frame asked for from Draw counts as one asked for from Update. |
| `func (clock *Clock) SleepUntilNextStep()` | SleepUntilNextStep waits until the next update step is due. |
| `func (clock *Clock) Step() float64` | Step is the clock's time step in seconds. |

### Kind

Kind says whether a window is shown.

```go
type Kind int
```

```go
const (
	// OnScreen is a window shown on the screen, the default.
	OnScreen Kind = iota
	// Headless draws one frame in a hidden window and saves it to Options.CapturePath.
	Headless
)
```

### Options

Options are what the window is: chosen before it opens.

```go
type Options struct {
	Kind Kind
	// Title and Version are shown in the window's title bar.
	Title   string
	Version string
	// Width and Height are the window's size in screen coordinates.
	Width  int
	Height int
	// MinWidth and MinHeight, when above 0, stop the window from being made smaller.
	MinWidth, MinHeight int
	// Background is the colour (red, green, blue, alpha from 0 to 1) a frame is cleared to.
	Background graphics.Vector
	// FixedStepSeconds is the time step of Callbacks.Update; 0 is 1/60 of a second.
	FixedStepSeconds float64
	// CapturePath is where a Headless application saves its frame (PNG); DefaultCapturePath
	// when empty.
	CapturePath string
	// DrawOnDemand draws only when something happens (input, a resize, a frame asked for with
	// Input.RequestFrame, or opengl.Wake from another goroutine) instead of every frame: the
	// program sleeps in between, which an interface that is mostly still needs for the battery.
	// A frame the program asked for soon (from Update or Draw: the next of an animation) runs
	// the steps its time holds, so the animation keeps its pace; a frame that answers input, or
	// one asked for a wait ahead (a caret's blink, 100 ms or more), runs one step, however often
	// it repeats: a caret blinks every half second too. An animation slower than ten frames a
	// second asks for its frames sooner and draws the same picture until it moves, or moves by
	// the time (Input.Time), not by the steps. Needs Application.Input.
	DrawOnDemand bool
	// FlatOnly asks for a window with no depth or stencil buffer: a program that only draws flat
	// shapes (an interface, see opengl.FlatRenderer) saves a buffer the size of the window, about
	// 14 MB for a 1280 × 720 window on a high-density screen. It also skips the 3D renderer's
	// shaders and its part of each frame (the flat renderer clears and draws the whole window), and
	// on a Mac with two GPUs lets the system keep the window on the integrated, low-power one.
	FlatOnly bool
	// DisableVsync draws frames as fast as possible instead of waiting for the display (benchmarks).
	DisableVsync bool
	// ShowFramesPerSecond writes the frames drawn each second in the title, for a window that
	// draws every frame (not on demand).
	ShowFramesPerSecond bool
}
```

| Function or method | |
|---|---|
| `func (options Options) CapturePathOrDefault() string` | CapturePathOrDefault returns where a Headless application saves its frame. |

### Surface

Surface is what a platform knows of the surface a frame is painted on.

```go
type Surface struct {
	Resized bool // its size changed since the last frame: a step runs now, so the frame fits it
	Fresh   bool // new (back from the background) and empty: painted even if the frame repeats
	Behind  bool // behind its window's new size (a rotation), which it takes once a frame is shown
	// Exposed: the system asked to see it again (a desktop window's refresh while it is resized),
	// so it is painted even when no step ran, unless the picture repeats the last
	Exposed bool
}
```

### Unbuilt

Unbuilt is a backend not built yet: its window (Backend) and its immediate-mode renderer (immediate.Renderer) in one value, every method returning the backend's NotImplemented code, and SetMatrices doing nothing. The software, Vulkan and WebGPU backends are Unbuilt, and so is Metal's immediate-mode window, so a program can name them before they draw: var Window = window.Unbuilt{NotImplemented: NotImplemented}

```go
type Unbuilt struct {
	NotImplemented error // the backend's code, which errors.Is finds
}
```

| Function or method | |
|---|---|
| `func (backend Unbuilt) Draw(app *Application) error` | Draw returns NotImplemented. |
| `func (backend Unbuilt) RenderImage(space graphics.CoordinateSpace, bytes []byte, centre graphics.Vector, width float32, height float32, shader *string) error` | RenderImage returns NotImplemented. |
| `func (backend Unbuilt) RenderModel(space graphics.CoordinateSpace, model *immediate.Model, shader *string) error` | RenderModel returns NotImplemented. |
| `func (backend Unbuilt) RenderObject(space graphics.CoordinateSpace, vertices []graphics.Vector, shader *string) error` | RenderObject returns NotImplemented. |
| `func (backend Unbuilt) RenderPolygon(space graphics.CoordinateSpace, coordinates []graphics.Vector, shader *string, fill bool) error` | RenderPolygon returns NotImplemented. |
| `func (backend Unbuilt) RenderRectangle(space graphics.CoordinateSpace, centre graphics.Vector, width float32, height float32, shader *string, fill bool) error` | RenderRectangle returns NotImplemented. |
| `func (backend Unbuilt) RenderTriangle(space graphics.CoordinateSpace, coordinates []graphics.Vector, shader *string, fill bool) error` | RenderTriangle returns NotImplemented. |
| `func (backend Unbuilt) Run(app *Application) error` | Run returns NotImplemented. |
| `func (Unbuilt) SetMatrices(projection, view, model graphics.Matrix)` | SetMatrices does nothing yet: it has no error to return. |

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
