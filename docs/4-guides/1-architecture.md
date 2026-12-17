# 🧭 Architecture

Go Renderer is a small renderer written in Go to learn how 3D graphics work from the inside. It
offers two ways to draw:

- **Immediate mode**: your program says "draw this triangle, this image, this model" every frame.
  Simple, and good for learning the pipeline.
- **A retained scene**: a whole world (terrain, towns, forests, sea, sky) is loaded once from a glTF
  file and the renderer draws it every frame, as fast as it can. This is what the viewer and the
  simulators use.

The renderer only draws. It does not know what a town or a season is: other programs change the
scene, and it shows the result.

<p align="center">
  <img alt="Immediate mode: your program's Update and Draw call the hand-written immediate.Renderer contract, drawn by the opengl or metal backend (software, vulkan and webgpu are placeholders that draw nothing yet). A retained scene: glTF 2.0 through gltf into scene and sceneplan, drawn by the scene renderers: opengl and metal on the desktop, gles in browsers and on Android" src="../images/two-ways.svg" width="880">
</p>

## Packages

| Package | Role |
|---|---|
| `graphics` | Vectors, matrices, coordinate spaces and transformations |
| `window` | A program in a window: what the window is (`Options`), what runs every frame (`Callbacks`: a fixed-step `Update`, `Draw`) and what both share (`Application`); and what the desktop, browser and Android loops share: the fixed-step clock and update step, `SettleForCapture` for a capture at rest, `Clock.Frame`, which runs a frame (its steps, then its painting when one is wanted), and `FollowedAtOnce`, whether the next one comes at once |
| `immediate` | The hand-written immediate-mode contract: `Renderer`, `Mesh`, `Model` |
| `backend/opengl`, `backend/metal` | Backends behind the contract (`opengl.Window` and `opengl.Renderer`); OpenGL is the complete one. `metal` also has `FlatWindow` and `FlatRenderer` for a flat interface, and `SceneWindow` and `SceneRenderer` for a scene, through Metal on macOS ([how](7-metal.md)) |
| `backend/software`, `backend/vulkan`, `backend/webgpu` | Placeholders that draw nothing yet. Each one's `Window` and `Renderer` are one `window.Unbuilt` value holding its package's code, so every method returns its `NotImplemented` (`software.not-implemented`, `vulkan.not-implemented`, `webgpu.not-implemented`, checked with `errors.Is`), and `SetMatrices` does nothing. To draw, use `opengl` or `metal` |
| `failure` | Error codes: `failure.Define` declares one, `failure.Wrap` adds details; check them with `errors.Is` |
| `internal/shading` | What the backends' shaders agree on (a sharp picture's offset, ambient light, the backdrop blur's weights); each backend keeps its own shader sources (OpenGL's 3D scene in `backend/opengl/*_shaders.go`; the overlay's, for OpenGL and OpenGL ES alike, in `backend/gles/shaders.go`) |
| `internal/sceneplan` | Decides what a frame of a scene draws, for any backend: the draw commands in order, culling and levels of detail, instance batches, where the shadow and ground depth maps look |
| `internal/handles` | What a backend made on the GPU for a scene's thing (a mesh's buffers, a sky image's texture), kept in its `GPU` field once for each renderer that draws it: two windows each have their own graphics context, and each draws with its own names. gles and opengl use it; Metal keeps one handle per thing, and the 3DS its own records |
| `overlay/internal/colourfont`, `overlay/internal/colourfont/colourfonttest` | Reads colour emoji fonts whose emoji are PNG pictures (CBDT and CBLC tables), which `x/image` does not: the overlay draws its emoji with it. `colourfonttest` makes small such fonts for tests |
| `platform/android/internal/deadkeys` | What a keyboard's dead keys type: the accent goes on the next character, as Unicode composes them (´ then e is é, through `internal/grapheme`). Plain Go, so Android's keys are tested on any computer |
| `internal/fitting` | Fits what a program hands a device to what it can take, when a backend uploads: a picture larger than the largest texture is shrunk, a mesh with more vertices than its indices can number is split |
| `internal/grapheme` | What Unicode says of a character's place in a grapheme cluster, the stretch a reader sees as one character (an accent and its letter, a flag, a skin tone and its emoji), for whoever cuts a text to fit; and Unicode's compositions of a letter and an accent (e and ´ are é), from a table generated from Unicode's data, which the overlay draws whole and dead keys type |
| `platform/nintendo3ds/internal/etc1` | Encodes 4 × 4 blocks of pixels in ETC1, Khronos' compressed texture format. The 3DS keeps its ETC1 textures with it, laying the blocks out as its GPU reads them |
| `overlay/internal/circlemask` | Draws anti-aliased circles as grey masks (a filled disc, a ring, a soft shadow), which the overlay keeps in its atlas and stretches into pills, borders and shadows |
| `internal/collectortest` | Helps tests wait for the garbage collector: until what they expect is freed, up to a deadline long enough for a loaded machine, after the cleanups earlier tests left have run |
| `overlay/internal/fontfiles` | Finds and reads the system's font files: the interface fonts `overlay.SystemFonts` hands out (named by the desktop through fontconfig, or found by name), the fallback fonts for the characters a program's fonts lack, mapped rather than copied, and read through a guard so a file another program writes over costs a glyph, not the program |
| `scene/sample` | A made-up island that uses every feature the renderers draw, for tests and comparisons |
| `water` | The sea, rivers and waterfalls, built on the core's generic pieces: a sea of two nodes that follow the camera, with tides; shadings for OpenGL, OpenGL ES and Metal and a simple look for the 3DS; where the walker cannot go (`Sea.Blocks`) |
| `water/waterfile` | The glTF extension that reads a file's water extras into the `water` package's sea, rivers and waterfalls (`waterfile.NewReader`) |
| `backend/gles` | Renderers written once for OpenGL ES (WebGL2 in browsers, Android): a flat `FlatRenderer` and a simple `SceneRenderer`, over a small interface each platform implements ([in a browser](5-web.md)). The desktop's OpenGL implements it too, and draws its overlay and `opengl.FlatRenderer` through it |
| `platform/browser` | Built only for WebAssembly: a canvas as the window, its events as input, WebGL2, and the loop over `requestAnimationFrame` |
| `platform/nintendo3ds` | Draws through the Nintendo 3DS's graphics chip with citro3d, built only for the `nintendo3ds` target (TinyGo); its matrix conversions are plain Go, tested on any computer ([on the 3DS](8-3ds.md)) |
| `platform/android` | Built only for Android: the program as a NativeActivity's shared library, its window, touches and drawing thread, direct OpenGL ES calls ([on Android](6-android.md)) |
| `platform/android/internal/keyreading`, `platform/android/internal/pointerreading`, `platform/android/internal/framepacing` | Android's keys, pointers and frame pacing in plain Go, so their rules are tested on any computer: a key by what the keyboard's layout writes on it, shortcuts and dead keys; a touch screen's fingers and pen, a mouse, and a touchpad's swipe and pinch; at most one frame per interval, and when the next is due. The android package reads the events in cgo and hands each over |
| `platform/android/internal/crashreport`, `platform/android/internal/emojipicture`, `platform/android/internal/orientation`, `platform/android/internal/videoframe` | What the android package gets from the system, read in plain Go so it is tested on any computer: the last run's crash report (`LastCrash`), an emoji picture as Java hands it over, the rotation sensor's reading turned into the screen's orientation, and a film's decoded frame turned into RGBA |
| `platform/android/callmain` | Starts a program's `main` inside the shared library Android loads, which Go does not do there by itself; a package of its own because it holds Go assembly, which a package using cgo cannot |
| `platform/android/java` | The little Java an Android program carries, as source for the tool that packages it: what Android only offers to Java (a screen reader's view of the window, the view the on-screen keyboard types in, the phone's own emoji) |
| `window/desktop` | The desktop's window, through GLFW, and its loop, which both OpenGL and Metal use: GLFW events and input, drawing on demand, the fixed-step clock, redrawing while resizing, the pointer's shape and lock |
| `scene` | The retained, backend-independent scene, with its overlay (labels, header, notices). A program tells the renderers what it changed through change marks (`Dirty`, `Instances.MarkChanged`), which every renderer reads with `TakeChanges` (`scene/changes.go` says who sets and who takes each) |
| `gltf` | glTF 2.0 loading, including the renderer's extras |
| `overlay` | Lays out the overlay as rectangles of one atlas of glyphs, icons and rounded corners (no graphics context needed) |
| `overlay/lucide` | The Lucide icon font and its table from icon names ("anchor", "clock"…) to characters, embedded so the overlay draws icons by name |
| `svg` | Reads SVG pictures, the format icon sets are drawn in, and draws them at any size: paths and shapes, groups, transforms, fills and strokes in plain colours; what icons do not use is left out without failing |
| `draw2d` | A list of flat shapes (rounded rectangles, shadows, text, icons, pictures, clips, layers) to paint over the view, filled by a program or an interface library |
| `input` | A backend-independent snapshot of what a person does: held keys and buttons, presses and releases, double clicks, typed characters, touches and pinches, game pads and what their buttons are printed with, the system's back, and what an interface claimed. Backends write it through `Feed`; what a program asks of its window (clipboard, pointer shape and lock, whole screen) is `Requests` |
| `viewpoint` | Where a scene is seen from, as maths alone: the `Lens` (an eye, where it looks, how the view is projected), the ray through a point of the window (`RayThrough`) and where it meets a plane or the ground, and for a headset the room's place in the scene (`Rig`) and one lens that holds every eye's view (`CoveringLens`, [headsets](14-headsets.md)). It reads no input, so what plans or draws a frame from a `Lens` needs none |
| `viewpoint/camera` | The controllers that move a viewpoint from input: orbit, walk and map, and a headset's rig walked with a pad's sticks (`RigWalk`). Each reports the way it faces as a heading and can be turned to one (`Heading`, `Face`), so a switch between controllers keeps the view's direction |
| `viewer` | The interactive explorer behind `cmd/visor` |
| `cmd/triangle` | The smallest immediate-mode program: a triangle and a rectangle, drawn by the backend `-backend` names |
| `cmd/visor` | The viewer as a program |
| `cmd/web-island`, `cmd/web-emoji` | Programs for a web browser, through WebGL2: the sample island to turn around, and labels with emoji drawn in colour |
| `cmd/triangle3ds`, `cmd/lights3ds`, `cmd/lamps3ds` | Programs for the Nintendo 3DS: a first triangle with frame times, 2D lights on panels, and point lights over a floor at night |

A piece belongs in the renderer when it draws with the GPU or lives on the drawing contract; one
that needs only the public API lives in its own library. Go for Meta Quest's `openxr`, the headset's
OpenXR session, is one: it needs only `platform/android`, `backend/gles`, `graphics`, `input` and
`failure`, so it lives with the headset it is for, in
[Go for Meta Quest](https://github.com/akrck02/go-meta-quest).

## 🧱 The packages, in floors

Think of the packages as a building: each floor rests on the ones below and never on those above.
A package sits one floor higher than every package of Go Renderer it imports. On the ground floor
(0) are the packages that import none of the others: `graphics`, `input`, `failure`. You can read
the code from the bottom up and never meet a name you have not seen yet.

The floors are not chosen by taste: the imports decide them. `docs/4-guides/floors.py` reads them
with `go list`, for every build a package has (the desktop, the browser, Android, macOS, the 3DS,
and the tags that change the overlay's fonts and icons), and writes the diagram below.

<!-- floors: written by docs/4-guides/floors.py -->

```
7  cmd/visor
6  cmd/triangle · cmd/web-emoji · cmd/web-island · viewer
5  backend/opengl · cmd/lamps3ds · cmd/lights3ds · cmd/triangle3ds · platform/android ·
   platform/browser
4  backend/gles · backend/metal · platform/nintendo3ds · scene/sample · water/waterfile
3  backend/software · backend/vulkan · backend/webgpu · gltf · internal/handles · internal/sceneplan ·
   overlay · water · window/desktop
2  platform/android/internal/keyreading · scene · svg · viewpoint/camera · window
1  draw2d · immediate · overlay/internal/colourfont · overlay/internal/fontfiles ·
   platform/android/internal/deadkeys · platform/android/internal/orientation ·
   platform/android/internal/pointerreading · viewpoint
0  failure · graphics · input · internal/collectortest · internal/fitting · internal/grapheme ·
   internal/shading · overlay/internal/circlemask · overlay/internal/colourfont/colourfonttest ·
   overlay/lucide · platform/android/callmain · platform/android/internal/crashreport ·
   platform/android/internal/emojipicture · platform/android/internal/framepacing ·
   platform/android/internal/videoframe · platform/android/java · platform/nintendo3ds/internal/etc1
```

<!-- end of floors -->

When a change makes a package climb, it has started to lean on something above it, and that is
worth a second look. `rules/architecture_test.go` checks that this diagram still holds.
It also checks the rules that matter most:

- Every backend sits in `backend/`, and every platform in `platform/`: none at the root.
- No backend or platform imports another, nor a package inside another. The backends in
  `backend/` other than `gles`, and the platforms in `platform/`, share what they have in common
  through the packages below them (`backend/gles`, `internal/sceneplan`, `overlay`), never through
  each other.
- A package that moved to a library of its own (`openxr`) is not left here.
- The scene and what a program fills it with (`graphics`, `scene`, `gltf`, `svg`, `draw2d`,
  `input`, `viewpoint` and its `camera`, `failure`) import no backend, platform or window: they
  work in a test, on any device.
- What sits in an `internal/` folder (the module's, or a package's own, as
  `platform/android/internal/keyreading`) serves the packages above it and imports none of them:
  only the packages of the rule before and other `internal/` ones.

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
The smallest program that does it is `cmd/triangle`: `go run ./cmd/triangle` draws a triangle and
a rectangle through OpenGL (`-backend` names another, which says it is not built yet).
`window.Application.Update` runs at a fixed time step before every frame, so motion does not
depend on the frame rate.

An application that is mostly still (a window of controls) sets `DrawOnDemand`: the loop then
sleeps in `glfw.WaitEvents` and draws only when input arrives, when the program asked for a frame
with `input.State.RequestFrame` (a caret's next blink), or when another goroutine calls
`opengl.Wake` (or `desktop.Wake`). A frame asked for soon, from `Update` or
`Draw`, is the next of an animation and is owed the time that passed, so the animation keeps its
clock's pace; a frame that answers input after a wait, or one asked for a wait ahead (a caret's
blink, 100 ms or more), runs one step: nothing moved meanwhile. The loop cannot tell a slow
animation from a wait by how often it asks (a caret blinks every half second, a log is read
every quarter), so an animation slower than ten frames a second asks for its frames sooner, or
moves by `input.State.Time` rather than by counting steps.
A frame with input is followed by one more, so hover looks
catch up with a layout that just changed. Idle, it uses no processor while no
pad is connected; with one, it looks at the pad about 60 times a second, since GLFW raises no
event for pads (see [pads and keys](11-pads-keys-and-the-whole-screen.md)). `Application.Unchanged` lets an application say a frame would repeat
the last one shown (Go UI compares `draw2d.List.Fingerprint`), and the loop then neither draws nor
presents it.

Every loop (the desktop's, the browser's and Android's) runs each frame with
`window.Clock.Frame`, so its pace follows the clock and not the frame rate: a frame runs as many
fixed steps as the time since the last one requires, at most a quarter of a second's worth after a
stall. In the default, continuous mode a frame is drawn only after an update step, so a display
faster than the updates does not draw the same picture twice. Two kinds of frame borrow a step from
the next ones' time when none is due. A frame of a new size does, so a layout made in `Update` is
made for the size it is drawn at; a window dragged larger frame after frame borrows until a quarter
of a second is owed, and pays it back after. A frame of a program drawing on demand does too, since
input or the program asked for it; one that finds that step still owed runs none, and asks for a
frame when the next step is due. So an animation drawn on demand, which asks for every next frame,
keeps the clock's pace at 20 frames a second as at 144. One that asked for no frame was idle,
with nothing moving, so the time it waited for input is not owed: the press that wakes it runs
one step, not a quarter of a second's. While a
window is being resized, it is redrawn from GLFW's refresh callback, since macOS holds the loop
until the mouse is let go.

This loop lives in `window/desktop` and knows nothing about the graphics interface: `desktop.Run`
takes the window, the application and a function that draws and shows one frame. The OpenGL
backend and the Metal flat window both use it, so they behave the same way.

The loop needs the window's sizes at every frame, and each of GLFW's getters costs an allocation
for every number it hands back through C. So the loop keeps them, and reads them again only after
GLFW's size, framebuffer size or content scale callback says they changed: a frame allocates
nothing. A program that sets one of those callbacks itself should call the one it replaces (the
`Set…Callback` methods return it), or the loop keeps drawing at the old size.

## The retained scene

`scene.Scene` is a description of a 3D scene that does not depend on any backend:

- **Nodes** with transforms, children, names and tags (the glTF extras), drawing meshes. A node
  that `FollowsCamera` is moved under the camera in every frame, for a surface that is everywhere
  (an endless ground, a sky dome): it is never culled, casts no shadow and is drawn last of its
  kind.
- **Meshes** with positions, per-vertex normals, colours and UVs, indices and a **material**:
  `lit`, `unlit` or `glow`, with an optional texture (a picture of the program's, or
  a built-in one: cobbles, masonry, planks, panels, grid…), a glow, a sway (how much the wind
  bends it) and a depth bias. A material may also carry its own `Shading`: sources for each
  shading language, a simple look for chips without fragment shaders, up to eight parameters and
  two `DataTexture` grids, and whether it reads the ground's depth below it.
- **Instances**: one mesh drawn many times (GPU instancing), each copy with its transform and tint.
- **Levels of detail**: simpler versions of a mesh for when it looks small on screen.
- **The environment**: sun, sky, fog, wind, snow and foliage tint, and the vertical
  exaggeration. `scene.Sky` describes the sky over a whole day, and `Environment.Daylight()`
  derives, from the sun's height, the sky colours and the light of the moment (sun by day, moon by
  night). An `Environment` written by hand may leave its light out: `Effective()` gives
  each zero field its default, unless `ExactLight` says the zeros were meant (as `New` and the
  gltf sets it).

Meshes and instances can be marked `Dirty` so a simulation changes them and the backend uploads
them again; `Instances.MarkChanged(indices...)` uploads only the instances that changed.
One scene may be drawn by several renderers (two windows, a view and a small map), so the marks
are counted rather than cleared away. Every reader of a mark, a backend or a planner, calls
`TakeChanges` on the mesh, instances or data texture: it counts any pending mark into a
version and returns it, and a version other than the one the reader kept is a change. Instances
also keep the indices marked, which each planner reads from the version it last applied
(`ChangedSince`). Each renderer's GPU handles keep the version they were filled at, so the second
window uploads again what the first took the mark of. gles and opengl keep it through
`internal/handles`, the 3DS and Metal in their own records. A thing copied by value (`variant := *mesh`, `night := *day`, given a shape or a picture
of its own) carries the original's handles in its `GPU` field. `internal/handles` keeps each list
with the field it was made in, so a copy's field, at another address, is given a list of its own
and the copy is uploaded as new, for meshes, instances, data textures and sky images alike.
Metal, which keeps its handles without it, would still draw such a copy with the original's.
`GroundHeight(x, z)` answers the height of the walkable meshes through a grid index. Its cells are
about as wide as a typical triangle, and only the cells that hold ground are kept, as a sorted
list: ground far apart (an island and a rock far out at sea) costs no cells in between, and no
cell holds the whole island. Triangles too wide for those cells, when there are many (wide fields
beside a detailed path), get a coarser grid of their own. A walkable node that moves (a raft) gets
its own small index the first time it moves, built again each time it moves after that: a frame
pays for the raft's triangles, not the island's.

## Loading

`gltf.LoadScene` reads glTF 2.0 (`.glb` or `.gltf`): the node hierarchy, `COLOR_0`, quantized
attributes (`KHR_mesh_quantization`: integer positions, normals, colours and indices),
`EXT_mesh_gpu_instancing` (with a `_COLOR` per instance), and the renderer's
[extras](4-gltf-extras.md): environment, sky, material kinds, levels of detail and walkable
ground. Extras the loader does not know, such as a file's sea, are read by the extensions the
program passes in (`gltf.Extension`; `waterfile.NewReader()` for water).

`gltf.ReadScene` reads the same from a `.glb`'s content (any `io.Reader`), for programs with no file system
(a web page) or that carry their scene inside them.

## The scene renderers

Two draw the whole frame: `opengl.SceneRenderer` and, on macOS, `metal.SceneRenderer` (the viewer
chooses with `-backend`; Metal by default on macOS). `gles.SceneRenderer` draws a simpler one in
browsers and on Android, with no shadows or sky dome. What a frame draws is decided once, in
`internal/sceneplan`, which makes no graphics calls; each backend only uploads and draws that plan.
The planner even walks the plan for them (`Planner.Walk`, `Planner.DrawCommand`). It switches the
blending, picks each mesh or batch and its level's material, and counts the draws. A backend
gives it a `Drawer`, four methods that make the GPU calls, so the three of them cannot drift
apart in what they draw. The Nintendo 3DS keeps its own walk.
The OpenGL and Metal shaders are faithful translations of each other. Their captures of the sample island match
except for rounding and where two surfaces lie in the same plane (`cmd/visor`'s
`TestMetalDrawsTheSceneLikeOpenGL`; [side by side, and measured](7-metal.md)).

Each uploads each mesh once and draws an instanced node in one call per level of detail, so a
forest of a hundred thousand trees costs a few draw calls. Every frame goes through the same passes:

<p align="center">
  <img alt="The six passes of a frame in order: 1 culling, what is in view at what detail; 2 shadows, the scene seen from the sun; 3 scene, light, fog, patterns, snow and wind; 4 sky, day, night, stars and clouds; 5 water, depth, waves, tides and foam; 6 overlay, labels, header, notices and drawing" src="../images/frame-passes.svg" width="880">
</p>

1. **Culling.** Instances are kept in grid cells; cells outside the view frustum are skipped, and
   each cell picks a level of detail by its size on screen.
2. **Shadows.** A shadow map fitted around what the camera looks at, sized by its focus
   (`Lens.FocusDistance`: an orbit's distance to its target, a unit for a walker), rendered
   from the sun, filtered with PCF (`ShadowSettings`).
3. **Scene.** The opaque surfaces: sun or moon light with sky ambient, fog, procedural surface
   patterns, glowing materials, snow on surfaces facing up, the season's tint on foliage, wind
   sway on plants.
4. **Sky.** Drawn after the opaque scene, only where nothing covers it: a procedural day
   gradient, twilight glow, stars that turn around the celestial pole, a moon with phases that
   lights the night, clouds that drift with the wind, constellations, or skybox images
   (equirectangular panoramas or six cube faces, one for the day and one for the night).
5. **See-through surfaces**, after the sky, farthest first. A surface whose shading reads the
   ground's depth below it learns it from the ground depth map: a top-down depth map of the
   ground, drawn before the shadows only when a surface in the frame reads it, once per scene and
   again when a ground mesh or its instances change (still marked `Dirty`, or at a version the
   map was not drawn from). The `water` package's sea is one such surface.
6. **Overlay.** Labels over things in the world, a header and fading notices, and on top of them
   a free 2D drawing (`Overlay.Drawing`, a `draw2d.List`), in screen space from two atlases, one of
   glyphs and shapes and one of pictures (see [the overlay](3-overlay.md)).

### A surface with its own shading

Each scene shader is three parts, so a surface can bring its own look without forking the shader.
The **prelude** declares what any surface may read: the sun and its light, the sky's colours
from above, at the horizon and from below, the night's brightness, the time, the camera, the
shading's own `Parameters` (`shadingParameters[8]`) and data textures (`shadingDataFirst`,
`shadingDataSecond`), and `groundHeightBelow(xz)` with `groundDepthAvailable`. It also offers the
core's lighting as functions (`shadeLit`, `sunVisibility`, `lampLight`). Then comes
**`surfaceShading`**, the core's by default, and **`main`**, which gathers the material's colour,
calls `surfaceShading`, and adds the fog and the gamma.

A material whose `Shading` has a source for the backend is drawn by a program of its own: the
same prelude and `main` around that source's `surfaceShading`, and its `displaced(world)` when it
`MovesVertices`. Only the main pass moves the vertices: the shadow map and the ground depth map
draw the mesh where it stands, so a surface that moves far casts its shadow from its still place
(fine for waves, wrong for a flag that flaps a metre). The program is built the first time the material is drawn, kept in
`Shading.GPU` as a mesh keeps its buffers, and given the frame's light the first time each frame
uses it, so drawing it allocates nothing. Like a mesh's buffers, the program and the shading's
data textures leave the GPU a frame after the program lets go of the shading and the collector
frees it, so a program that makes shadings again and again does not fill the GPU. A source that does not compile is drawn by the core's
shading, and the renderer keeps why (`opengl.SceneRenderer.ShadingError`). The inputs are listed
at the top of `backend/opengl/scene_shaders.go`; `backend/opengl/shading_programs_test.go` draws a
made-up lava through them.

The other backends keep the same names, each in its own language:

| Backend | Source it reads | What differs |
|---|---|---|
| `opengl` | `Sources.OpenGL`, GLSL 4.1 | data textures in 32-bit floats |
| `gles` | `Sources.OpenGLES`, GLSL ES 1.00 | data textures in half floats (zeros on OpenGL ES 2); no ground depth map, so `groundDepthAvailable` is false; the time is `SceneRenderer.Seconds` |
| `metal` | `Sources.Metal` | the inputs are function arguments (`frame`, `draw`, `shading`, the textures), listed at the top of `backend/metal/scene_shaders.go`; each shading gets three pipelines (opaque, blended, added) |
| `nintendo3ds` | none: no fragment shaders | draws `Shading.Simple`, a `SimpleLook`, baked or on the GPU (the sky sheen) |

A GLSL source holds both stages and keeps each in `#ifdef VERTEX_STAGE` or
`#ifdef FRAGMENT_STAGE`. Fog and gamma always stay in the core's `main`.

### Water, a package built on these pieces

The `water` package is the first real user of all three pieces: a material's own shading, the
ground depth map and the nodes that follow the camera. It sits beside the core, imports only
`scene` and `graphics`, and draws nothing itself, as three.js keeps its water among its add-ons.
`water.Sea` adds two nodes that follow the camera, a surface grid with small cells near the
camera and a dark floor; its shading reads the ground's depth for the colour and the shore,
moves its vertices for the tides, and keeps the colours, depths, wave length and tide angle in
its parameters, the tide's grids in a data texture. `water.River` and `water.Waterfall` are
shadings for a river's material and a waterfall's. Its sources are in `water/sources_*.go`, one
file per shading language.

`water/waterfile` reads the same from a glTF file's extras, as an extension a program passes to
`gltf.LoadScene`; it is a package of its own so that a program that makes its water in code (the
web island) does not carry the glTF loader. `Sea.Blocks` tells the viewer where the walker cannot
go (`viewer.Options.Blocked`).

The core knows nothing of water: no type, kind or shader of the core names it, and a rules test
(`rules/water_outside_the_core_test.go`) keeps it so. What replaced each name the core had is on
[moving to v0.5](../6-project/3-moving-to-v0.5.md#water-moved-out-of-the-core).

### What each renderer draws of a material

A material asks something of the renderer with each of its fields. A field a renderer forgets is
drawn as if it were not set, and nothing says so, so the asks are written down once, in
`sceneplan`'s `materialNeeds`. Some are worked out by the planner for every renderer (its function is
named below), and a renderer honours them by calling it, or by drawing the values it gives (a
`Drawer` that handles `BlendAdditive`); the others each renderer reads itself.
This table says which renderer honours which, and a test
(`internal/sceneplan/material_needs_test.go`) checks it against their code: a renderer that starts
or stops honouring a field changes this table too. Only a use that can change what is drawn
counts: a field read into `_` honours nothing, and an answer only compared with some of its values
honours only the fields they stand for (`BlendingOf(command) == BlendAdditive` says nothing of
`Transparent`).

| Field | What it asks | Worked out by | opengl | gles | metal | nintendo3ds |
|---|---|---|---|---|---|---|
| `Name` | nothing: it names the material for people and files | — | — | — | — | — |
| `Kind` | a shading model: lit, unlit or a glow | each renderer | yes | yes | yes | yes |
| `BaseColor` | a colour multiplied with the vertex colours | `sceneplan.BaseColorOf` | yes | yes | yes | yes |
| `DoubleSided` | both faces drawn; when false, the back is left out | each renderer | yes | yes | yes | no |
| `Transparent` | blending over what is behind, drawn after what is opaque | `sceneplan.BlendingOf` | yes | yes | yes | yes |
| `AlphaCutoff` | nothing drawn where the opacity is under it | each renderer | yes | yes | yes | yes |
| `Additive` | its light added to what is behind | `sceneplan.BlendingOf` | yes | yes | yes | yes |
| `Sway` | the mesh bent by the wind | each renderer | yes | no | yes | no |
| `DepthBias` | the surface pulled towards the camera along its line of sight, over the ground's far versions, in the camera's view only | each renderer | yes | yes | yes | no |
| `Foliage` | the environment's foliage tint | each renderer | yes | no | yes | no |
| `Texture` | a picture laid over the surface | `sceneplan.IsTextured` | yes | yes | yes | yes |
| `TextureScale` | the texture repeated so many times for each unit of UV | `sceneplan.TexturePlacement` | yes | yes | yes | yes |
| `TextureOffset` | the texture moved along u and v | `sceneplan.TexturePlacement` | yes | yes | yes | yes |
| `Shading` | the surface drawn by its own shading, with the ground depth map when it asks | each renderer | yes | yes | yes | yes |

## Input, cameras and the viewer

The window backend feeds `input` with a snapshot of the keyboard and the mouse: what is held, and
what happened since the last update step (keys and buttons that went down or up, keys repeated by
the system, characters typed, which click of a double click a press was). An interface drawn over
the view can **claim** the mouse or the keyboard for a step (`ClaimMouse`, `ClaimKeyboard`); the
viewer gives its cameras and shortcuts `State.Unclaimed()`, a copy without what was claimed, so a
slider being dragged does not turn the camera. The copy only hides input: what a camera asks
through it (`RequestFrame`, `TakeBack`, the whole screen) reaches the window. `State.Clicked(button)` tells a click from the end
of a drag: the button was let go within `ClickDistancePixels` of where it went down
(`TapDistancePixels` for a finger), however it paused on the way, so a drag that turned the camera
plants nothing. When the mouse leaves the window with no button held, or a finger is lifted, the
pointer goes off the window (`CursorX` and `CursorY` far outside it), so nothing stays hovered; a
drag goes on past the edge. `camera.Orbit`
(drag, pan, zoom), `camera.Walk` (first person on the ground) and `camera.Map` (a flat map, from
above or isometric) turn it into a camera placement.

A game pad is read by position, whatever its maker: `PadA` is always the bottom face button, and
`State.PadLayout()` says what its maker prints on it ([pads and keys](11-pads-keys-and-the-whole-screen.md)).

On a touch screen the first finger is the pointer (`input.TouchPointer`): it moves the cursor and
holds the left button, so a tap is a click and a drag turns the orbit. A second finger lets the
button go, and every finger on the screen is in `State.Touches`. `input.TwoFingers` turns two
fingers, from one step to the next, into a `Gesture`: how much they spread apart, how much they
turned and how far their middle moved. `Orbit.Gesture` follows it as a map does: the ground between
the fingers stays between them while they pinch, twist and move; `Walk.Steer` walks as an on-screen stick says and `Walk.Turn` looks
around by a finger's movement. The cameras' copy (`Unclaimed`) keeps the touches, so a program
can tell which finger is on its own control, unless the interface claimed the mouse: then it has
none, and a pinch over a panel does not also zoom the camera. Two fingers let the pointer go, so
an interface that wants a pinch over it claims the mouse by where `State.Touches` are. A camera with an `OrthographicHeight` is
drawn without perspective: it shows that many scene units from the bottom to the top of the
window, and shadows and levels of detail follow that size instead of the distance to the camera.
The `viewer` package puts it all together: cameras, sun, fog, shadows, vertical exaggeration,
headless captures and benchmarks. `viewer.Run` takes an optional update function called at every
fixed step, so another program can change the scene while it is shown. Without one, the viewer
draws on demand: only while input arrives, a key is held or the view is still moving.
`viewer.Edit` is for programs that edit the scene: they run at every step with a `viewer.View`
that turns the pointer into a point on the ground, and the viewer still draws on demand.

## Simulations

The renderer draws the scene as it is and knows nothing about simulations. Moving things, wind
gusts, drifting clouds, the day cycle or growing cities live in the sibling project
[Go Simulator](https://github.com/akrck02/go-simulator), which changes the scene through `viewer.Run`. The renderer only
reads the state they leave: node transforms, `Environment.Wind`, `Sky.Clouds.Offset`, the sun
direction, the snow line and the foliage tint.

---

[← All the documentation](../1-overview.md)
