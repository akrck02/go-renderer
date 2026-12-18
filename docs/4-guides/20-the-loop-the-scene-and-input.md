# 🧩 The loop, the scene and input

This page is for someone who wants to change Go Renderer, or to see how its pieces work inside. It
follows a frame from the loop that runs it, through the scene it draws, to the input that moves the
cameras. The packages and the scene renderers are in [the architecture](1-architecture.md).

## The immediate-mode contract

An application implements an update and a draw, and calls the renderer every frame:

```go
type Renderer interface {
	RenderPolygon(space graphics.CoordinateSpace, coordinates []graphics.Vector, shader *string, fill bool) error
	RenderTriangle(space graphics.CoordinateSpace, coordinates []graphics.Vector, shader *string, fill bool) error
	RenderRectangle(space graphics.CoordinateSpace, centre graphics.Vector, width, height float32, shader *string, fill bool) error
	RenderImage(space graphics.CoordinateSpace, bytes []byte, centre graphics.Vector, width, height float32, shader *string) error
	RenderObject(space graphics.CoordinateSpace, vertices []graphics.Vector, shader *string) error
	RenderModel(space graphics.CoordinateSpace, model *Model, shader *string) error
	SetMatrices(projection, view, model graphics.Matrix)
}
```

Coordinates can be given in local, world or viewport space; the backend does the transformations.
The smallest program that does it is `cmd/triangle`. `go run ./cmd/triangle` draws a triangle and
a rectangle through OpenGL (`-backend` names another, which says it is not built yet).
`window.Application.Update` runs at a fixed time step before every frame, so motion does not
depend on the frame rate.

An application that is mostly still (a window of controls) sets `DrawOnDemand`. The loop then
sleeps in `glfw.WaitEvents` and draws only when input arrives. It also draws when the program
asked for a frame with `input.State.RequestFrame` (a caret's next blink). And it draws when another
goroutine calls `opengl.Wake` (or `desktop.Wake`). A frame asked for soon, from `Update` or `Draw`,
is the next of an animation. It is owed the time that passed, so the animation keeps its clock's
pace. Some frames run one step, as nothing moved meanwhile: a frame that answers input after a
wait, or one asked for a wait ahead (a caret's blink, 100 ms or more). The loop cannot tell a slow
animation from a wait by how often it asks. A caret blinks every half second, and a log is read
every quarter. So an animation slower than ten frames a second asks for its frames sooner, or
moves by `input.State.Time` rather than by counting steps. A frame with input is followed by one
more, so hover looks catch up with a layout that just changed. Idle, it uses no processor while no
pad is connected. With one, it looks at the pad about 60 times a second, since GLFW raises no
event for pads (see [pads and keys](11-pads-keys-and-the-whole-screen.md)). With
`Application.Unchanged`, an application says a frame would repeat the last one shown (Go UI
compares `draw2d.List.Fingerprint`). The loop then neither draws nor presents it.

Every loop (the desktop's, the browser's and Android's) runs each frame with `window.Clock.Frame`.
So its pace follows the clock and not the frame rate. A frame runs as many fixed steps as the time
since the last one requires. After a stall, that is at most a quarter of a second's worth, and
never more than a thousand steps. A frame within a millisecond of one step runs exactly one, so a
display's jitter never runs none and then two; the time it leaves out is given back later, so the
pace stays the clock's. In the default, continuous mode a frame is drawn only after an update step. So a display faster than the
updates does not draw the same picture twice. Two kinds of frame borrow a step from the next ones'
time when none is due. A frame of a new size does, so a layout made in `Update` is made for the
size it is drawn at. A window dragged larger frame after frame borrows until a quarter of a second
is owed, and pays it back after. A frame of a program drawing on demand does too, since input or
the program asked for it. One that finds that step still owed runs none. It asks for a frame when
the next step is due. So an animation drawn on demand, which asks for every next frame, keeps the
clock's pace at 20 frames a second as at 144. One that asked for no frame was idle, with nothing
moving. So the time it waited for input is not owed: the press that wakes it runs one step, not a
quarter of a second's. While a window is being resized, it is redrawn from GLFW's refresh
callback, since macOS holds the loop until the mouse is let go.

This loop lives in `window/desktop` and knows nothing about the graphics interface: `desktop.Run`
takes the window, the application, its clock and a function that draws and shows one frame. The OpenGL
backend and the Metal flat window both use it, so they behave the same way.

The loop needs the window's sizes at every frame, and each of GLFW's getters costs an allocation
for every number it hands back through C. So the loop keeps them. It reads them again only after
GLFW's size, framebuffer size or content scale callback says they changed: a frame allocates
nothing. A program may set one of those callbacks itself. It should then call the one it replaces
(the `Set…Callback` methods return it), or the loop keeps drawing at the old size.

## The retained scene

`scene.Scene` is a description of a 3D scene that does not depend on any backend:

- **Nodes** with transforms, children, names and tags (the glTF extras), drawing meshes. A node
  that `FollowsCamera` is moved under the camera in every frame. It is for a surface that is
  everywhere (an endless ground, a sky dome). It is never culled, casts no shadow and is drawn last
  of its kind.
- **Meshes** with positions, per-vertex normals, colours and UVs, indices and a **material**. The
  material is `lit`, `unlit` or `glow`, with an optional texture: a picture of the program's, or a
  built-in one (cobbles, masonry, planks, panels, grid…). It also has a glow, a sway (how much the
  wind bends it) and a depth bias. A material may also carry its own `Shading`. That holds sources
  for each shading language and a simple look for chips without fragment shaders. It also holds up
  to eight parameters, two `DataTexture` grids, and whether it reads the ground's depth below it.
- **Instances**: one mesh drawn many times (GPU instancing), each copy with its transform and tint.
- **Levels of detail**: simpler versions of a mesh for when it looks small on screen.
- **The environment**: sun, sky, fog, wind, snow and foliage tint, and the vertical
  exaggeration. `scene.Sky` describes the sky over a whole day. From the sun's height,
  `Environment.Daylight()` derives the sky colours and the light of the moment (sun by day, moon by
  night). An `Environment` written by hand may leave its light out. `Effective()` gives each zero
  field its default, unless `ExactLight` says the zeros were meant (as `New` and the gltf sets it).

Meshes and instances can be marked `Dirty` so a simulation changes them and the backend uploads
them again; `Instances.MarkChanged(indices...)` uploads only the instances that changed. One scene
may be drawn by several renderers (two windows, a view and a small map), so the marks are counted
rather than cleared away. They draw it one after the other, on one goroutine: drawing writes the
renderers' handles and takes the marks without a lock, so two goroutines drawing one scene race.
A simulation on a goroutine of its own sends its results to the drawing one, which writes them
into the scene between frames. Every reader of a mark, a backend or a planner, calls `TakeChanges` on
the mesh, instances or data texture. It counts any pending mark into a version and returns it. A
version other than the one the reader kept is a change. Instances also keep the indices marked,
which each planner reads from the version it last applied (`ChangedSince`). Each renderer's GPU
handles keep the version they were filled at. So the second window uploads again what the first
took the mark of. gles and opengl keep it through `internal/handles`, the 3DS and Metal in their
own records. A thing copied by value (`variant := *mesh`, `night := *day`, given a shape or a
picture of its own) carries the original's handles in its `GPU` field. `internal/handles` keeps
each list with the field it was made in. So a copy's field, at another address, is given a list of
its own, and the copy is uploaded as new. That holds for meshes, instances, data textures and sky
images alike. Metal, which keeps its handles without it, would still draw such a copy with the
original's.

`GroundHeight(x, z)` answers the height of the walkable meshes through a grid index. Its cells are
about as wide as a typical triangle. Only the cells that hold ground are kept, as a sorted list.
So ground far apart (an island and a rock far out at sea) costs no cells in between, and no cell
holds the whole island. Triangles too wide for those cells, when there are many (wide fields
beside a detailed path), get a coarser grid of their own. A walkable node that moves (a raft) gets
its own small index the first time it moves. It is built again each time it moves after that: a
frame pays for the raft's triangles, not the island's.

## Loading

`gltf.LoadScene` reads glTF 2.0 (`.glb` or `.gltf`): the node hierarchy and `COLOR_0`. It reads
quantized attributes (`KHR_mesh_quantization`: integer positions, normals, colours and indices). It
reads `EXT_mesh_gpu_instancing` (with a `_COLOR` per instance) and the renderer's
[extras](4-gltf-extras.md): environment, sky, material kinds, levels of detail and walkable
ground. Extras the loader does not know, such as a file's sea, are read by the extensions the
program passes in (`gltf.Extension`; `waterfile.NewReader()` for water).

`gltf.ReadScene` reads the same from a `.glb`'s content (any `io.Reader`). It is for programs with
no file system (a web page), or that carry their scene inside them.

## Input, cameras and the viewer

The window backend feeds `input` with a snapshot of the keyboard and the mouse. It holds what is
held, and what happened since the last update step. That is the keys and buttons that went down or
up, keys repeated by the system, characters typed, and which click of a double click a press was.
An interface drawn over the view can **claim** the mouse or the keyboard for a step (`ClaimMouse`,
`ClaimKeyboard`). The viewer gives its cameras and shortcuts `State.Unclaimed()`, a copy without
what was claimed. So a slider being dragged does not turn the camera. The copy only hides input:
what a camera asks through it (`RequestFrame`, `TakeBack`, the whole screen) reaches the window.
`State.Clicked(button)` tells a click from the end of a drag. It is true when the button was let
go within `ClickDistancePixels` of where it went down (`TapDistancePixels` for a finger), however
it paused on the way. So a drag that turned the camera plants nothing. The mouse may leave the
window with no button held, or a finger be lifted. The pointer then goes off the window (`CursorX`
and `CursorY` far outside it), so nothing stays hovered. A drag goes on past the edge.
`camera.Orbit` (drag, pan, zoom), `camera.Walk` (first person on the ground) and `camera.Map` (a
flat map, from above or isometric) turn it into a camera placement.

A game pad is read by position, whatever its maker: `PadA` is always the bottom face button, and
`State.PadLayout()` says what its maker prints on it ([pads and keys](11-pads-keys-and-the-whole-screen.md)).

On a touch screen the first finger is the pointer (`input.TouchPointer`). It moves the cursor and
holds the left button, so a tap is a click and a drag turns the orbit. A second finger lets the
button go, and every finger on the screen is in `State.Touches`. `input.TwoFingers` turns two
fingers, from one step to the next, into a `Gesture`: how much they spread apart, how much they
turned and how far their middle moved. `Orbit.Gesture` follows it as a map does. The ground
between the fingers stays between them while they pinch, twist and move. `Walk.Steer` walks as an
on-screen stick says, and `Walk.Turn` looks around by a finger's movement. The cameras' copy
(`Unclaimed`) keeps the touches, so a program can tell which finger is on its own control. If the
interface claimed the mouse, the copy has none, and a pinch over a panel does not also zoom the
camera. Two fingers let the pointer go. So an interface that wants a pinch over it claims the
mouse by where `State.Touches` are. A camera with an `OrthographicHeight` is drawn without
perspective. It shows that many scene units from the bottom to the top of the window. Shadows and
levels of detail follow that size instead of the distance to the camera.

The `viewer` package puts it all together: cameras, sun, fog, shadows, vertical exaggeration,
headless captures and benchmarks. `viewer.Run` takes an optional update function called at every
fixed step, so another program can change the scene while it is shown. Without one, the viewer
draws on demand: only while input arrives, a key is held or the view is still moving.
`viewer.Edit` is for programs that edit the scene. They run at every step with a `viewer.View`
that turns the pointer into a point on the ground, and the viewer still draws on demand.

## Simulations

The renderer draws the scene as it is and knows nothing about simulations. Moving things, wind
gusts, drifting clouds, the day cycle or growing cities live in the sibling project
[Go Simulator](https://github.com/akrck02/go-simulator), which changes the scene through `viewer.Run`. The renderer only
reads the state they leave: node transforms, `Environment.Wind`, `Sky.Clouds.Offset`, the sun
direction, the snow line and the foliage tint.

---

[← Architecture](1-architecture.md) · [All the documentation](../1-overview.md)
