# openxr

```go
import "github.com/akrck02/go-renderer/openxr"
```

> Built only with `GOOS=android`.

Package openxr shows a scene in a headset through OpenXR, the Khronos standard
that headsets' runtimes speak (a Meta Quest's among them).

On Android it opens the runtime's loader, libopenxr_loader.so, when the program
runs (there is no link-time dependency), and makes a session for the OpenGL ES
context that android.RunHeadset holds. Every frame it says where each eye is
and hands out a framebuffer for each, with a depth buffer; the program draws the
eyes and gives the frame back. The controllers come back as poses, triggers,
sticks and buttons, and Controls.Apply turns them into an input.State.

What the runtime asks, its session's states and the controllers' mapping to
input are plain Go and tested anywhere; talking to the runtime is built only for
Android (files tagged android).

### Constants and variables

```go
const MostPanels = 8
```

MostPanels is how many panels a session can have: each is a layer the runtime blends every frame, and runtimes take a handful.

```go
var (
	// LoaderNotFound is a program without libopenxr_loader.so, or a loader without its entry point.
	LoaderNotFound = failure.Define("openxr.loader-not-found", "the OpenXR loader could not be opened")
	// ExtensionMissing is a runtime without an extension the session cannot do without.
	ExtensionMissing = failure.Define("openxr.extension-missing", "the OpenXR runtime lacks a needed extension")
	// InstanceNotCreated is a runtime that would not start for the program.
	InstanceNotCreated = failure.Define("openxr.instance-not-created", "the OpenXR runtime could not be started")
	// HeadsetNotFound is a runtime with no headset to show the session on.
	HeadsetNotFound = failure.Define("openxr.headset-not-found", "no headset is available")
	// GraphicsUnsupported is an OpenGL ES context older than the runtime needs.
	GraphicsUnsupported = failure.Define("openxr.graphics-unsupported", "the OpenGL ES context is older than the runtime needs")
	// SessionNotCreated is a runtime that would not make a session, its spaces or its swapchains.
	SessionNotCreated = failure.Define("openxr.session-not-created", "the OpenXR session could not be made")
	// FramebufferIncomplete is a swapchain image OpenGL ES cannot draw into.
	FramebufferIncomplete = failure.Define("openxr.framebuffer-incomplete", "a swapchain image could not be made a framebuffer")
	// ControlsNotCreated is a runtime that would not take the controllers' actions.
	ControlsNotCreated = failure.Define("openxr.controls-not-created", "the controllers' actions could not be made")
	// FrameFailed is a frame the runtime would not wait for, begin, locate or take.
	FrameFailed = failure.Define("openxr.frame-failed", "the frame could not be shown")
	// PanelNotCreated is a panel the runtime would not make a swapchain for, or one past the most
	// a session has (MostPanels), or of no size.
	PanelNotCreated = failure.Define("openxr.panel-not-created", "the panel could not be made")
	// PanelNotDrawable is a panel's picture asked for outside a frame that is drawn.
	PanelNotDrawable = failure.Define("openxr.panel-not-drawable", "the panel can be drawn only in a frame that is shown")
	// PassthroughNotStarted is a runtime that has the passthrough extension but would not show the
	// room: the app may lack its permission or feature in its manifest.
	PassthroughNotStarted = failure.Define("openxr.passthrough-not-started", "the room could not be shown behind the scene")
	// SessionLost is a session the runtime took away, or one it would not poll for news, begin,
	// end or stop (xrPollEvent, xrBeginSession, xrEndSession, xrRequestExitSession): either way
	// the program has nothing left to show, and should end.
	SessionLost = failure.Define("openxr.session-lost", "the OpenXR session was lost")
)
```

Codes of the errors a session returns.

### Controls

Controls are both controllers and the menu button.

```go
type Controls struct {
	Left, Right Hand
	Menu        bool // the menu button went down since the controls were last read
}
```

| Function or method | |
|---|---|
| `func (controls Controls) Apply(state *input.State)` | Apply puts the controllers into the input state as a game pad, so cameras and interfaces written for one work in a headset: the left stick is the main stick, the right stick the second, A, B, X and Y and the sticks' clicks are the pad's buttons, and the menu button is the system's back. |

### Eye

Eye is one eye of a frame: where it is, what it sees, and where to draw it.

```go
type Eye struct {
	Pose          graphics.Pose        // in the session's space: metres, the floor at y 0 when the runtime has one
	Field         graphics.FieldOfView // see graphics.PerspectiveFromFieldOfView
	Target        gles.Framebuffer     // colour and depth, Width × Height; 0 when the frame is not to be drawn
	Width, Height int
}
```

### Frame

Frame is one frame of a headset's: whether to draw it, when it will be shown, and the eyes.

```go
type Frame struct {
	ShouldRender bool  // false: draw nothing, still give the frame back with EndFrame
	DisplayTime  int64 // when the runtime will show it, in its own nanoseconds (XrTime)
	Eyes         [2]Eye
	// Head is between the eyes, in the same space. It is never a zero rotation: the identity pose
	// (at the origin, looking down -Z) until the runtime knows where the head is.
	Head graphics.Pose
	// HeadTracked tells whether the runtime knows both where the head is and which way it looks
	// this frame. Before then (the headset just put on, tracking lost) Head is a guess or the
	// identity: do not place anything in the room by it.
	HeadTracked bool
}
```

### Hand

Hand is one controller at a frame's display time.

```go
type Hand struct {
	Grip, Aim      graphics.Pose // where it is held, and where it points (forward is -z)
	Tracked        bool          // the runtime knows where it is: Grip and Aim mean something
	Trigger        float32       // 0 to 1
	Squeeze        float32       // the grip button, 0 to 1
	StickX, StickY float32       // -1 to 1, right and up positive
	StickClick     bool          // the stick pressed in
	Upper, Lower   bool          // the face buttons: B and A on the right controller, Y and X on the left
}
```

### Options

Options are what a session is opened with.

```go
type Options struct {
	ApplicationName string // what the runtime shows of the program; "Go Renderer" when empty
	// Passthrough asks to see the room behind the scene, on headsets whose runtime has
	// XR_FB_passthrough (a Meta Quest): the room shows wherever the eyes' picture is transparent,
	// so draw it with gles' SceneRenderer.SeeThrough. Session.ShowsRoom tells whether it is shown;
	// without the extension the session opens as usual, with nothing behind the scene.
	Passthrough bool
}
```

### Panel

Panel is a flat picture the runtime places in the world, over what the eyes show: an interface the person reads in the headset. The runtime draws it itself, sharper than the same picture drawn into the eyes would be. A panel is drawn into (Target) only when its picture changes: the runtime keeps showing the last one.

```go
type Panel struct {
	// Pose is where the middle of the panel is and which way it faces, in the session's space: its
	// picture faces +Z, so a panel turned like the head faces whoever looks from its +Z side.
	Pose graphics.Pose
	// WidthMetres and HeightMetres are its size in the world (FitWidth keeps its pixels square).
	WidthMetres, HeightMetres float32
	// Shown puts it in the frames given back; a panel never drawn into shows nothing either way.
	Shown bool

	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func DetachedPanel(width, height int) *Panel` | DetachedPanel is a panel of width × height pixels no session made: it cannot be drawn (Target fails), only placed, for working out what a panel shows and where off the headset, as in tests. |
| `func PanelWithTarget(width, height int, target func() (gles.Framebuffer, error)) *Panel` | PanelWithTarget is a panel of width × height pixels whose picture is drawn where target says: for a program that composes panels itself, as one that stands in for a headset on a computer does. |
| `func (panel *Panel) FitWidth(metres float32)` | FitWidth makes the panel metres wide and as tall as its pixels' proportions say. |
| `func (panel *Panel) Height() int` | Height is the panel's picture's height in pixels, what it was made with. |
| `func (panel *Panel) Target() (gles.Framebuffer, error)` | Target takes the panel's image for this frame and hands out its framebuffer, Width × Height pixels with no depth buffer (gles.FlatRenderer draws into it). |
| `func (panel *Panel) Width() int` | Width is the panel's picture's width in pixels, what it was made with. |

### Session

Session is a program's session with a headset's runtime: its spaces, the eyes' swapchains and the controllers. Use it only from the drawing thread android.RunHeadset calls the frame function on: the swapchains' framebuffers belong to its OpenGL ES context.

```go
type Session struct {
	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func Open(headset android.Headset, options Options) (*Session, error)` | Open starts the runtime for the program and makes a session for the headset's OpenGL ES context, with its spaces, the eyes' swapchains and the controllers. |
| `func (session *Session) BeginFrame() (Frame, error)` | BeginFrame waits for the runtime's next frame, begins it, finds the head and the eyes, and takes an image of each eye to draw into. |
| `func (session *Session) Close()` | Close ends the session and lets go of the runtime. |
| `func (session *Session) EndFrame(frame Frame) error` | EndFrame gives the eyes' images back and ends the frame, showing them as a projection layer when the frame was to be drawn. |
| `func (session *Session) Exiting() bool` | Exiting tells whether the runtime asked the program to end, or was lost. |
| `func (session *Session) Finished() bool` | Finished tells whether the session may be closed: the runtime asked the program to end (Exiting), or the session RequestExit asked to stop has ended. |
| `func (session *Session) Focused() bool` | Focused tells whether the program has the controls (no system menu is over it). |
| `func (session *Session) NewPanel(width, height int) (*Panel, error)` | NewPanel makes a panel of width × height pixels, in the eyes' format, hidden until the program shows it (Panel.Shown). |
| `func (session *Session) PollEvents()` | PollEvents takes the runtime's news: the session begins when it is ready and ends when it is stopping, and a runtime going away or asking the program to leave makes Exiting true. |
| `func (session *Session) ReadControls(frame Frame) Controls` | ReadControls reads both controllers at the frame's display time, so a hand drawn in the frame is where the hand will be when it is shown. |
| `func (session *Session) RequestExit() error` | RequestExit asks the runtime to stop the session because the program wants to leave. |
| `func (session *Session) Running() bool` | Running tells whether frames are to be submitted: the session began and has not ended. |
| `func (session *Session) SRGB() bool` | SRGB tells whether the swapchains encode sRGB themselves: draw linear colour into them (gles' SceneRenderer.LinearOutput), or the picture comes out too bright. |
| `func (session *Session) ShowsRoom() bool` | ShowsRoom tells whether the room is shown behind the scene: the program asked for it (Options.Passthrough) and the runtime has it. |
| `func (session *Session) Vibrate(hand Side, amplitude float32, duration time.Duration) error` | Vibrate shakes a hand's controller, amplitude from 0 to 1, for a time: a touch the hand feels when something it points at answers. |

### Side

Side is a hand, to ask something of one controller (Session.Vibrate).

```go
type Side int
```

```go
const (
	// LeftHand is the controller in the left hand.
	LeftHand Side = iota
	// RightHand is the controller in the right hand.
	RightHand
)
```

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
