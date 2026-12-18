# 🍎 Metal: a backend for flat drawing

This page is for someone who wants to know how Go Renderer draws on macOS, and why through Metal.

**Status:** built. The flat path is what Go UI's window draws through on macOS by default, and the
3D scene renderer is what the viewer draws through on macOS by default. Pending a look on screen:
live resizing by dragging an edge, and a second screen with another scale.

## Why

OpenGL has been **deprecated on macOS since 2018** and is frozen at version 4.1. On Apple silicon it
runs as a translation layer over Metal (the driver reports "4.1 Metal"). It still ships in macOS 26.
Apple has announced no removal, but there are warning signs. A report from a macOS 27 beta tells
of an OpenGL application that would not start. And Chrome dropped its OpenGL backend on macOS, and
draws only through Metal.

It is **not** needed for performance or battery today. An interface that draws on demand sleeps
while idle, and each frame it does draw is a few draw calls. The translation layer costs about
0.1–0.2 ms of such a frame. Metal is insurance, plus a few things OpenGL cannot do on macOS:

- smooth live resizing (`presentsWithTransaction`), with AppKit asking for a frame at every new
  size, and a late frame pinned to the top-left corner rather than stretched;
- choosing the low-power GPU;
- pacing frames with the display.

## Why native Metal

cgo is already needed by GLFW, so Objective-C through cgo adds nothing new. It is the smallest and
most direct way, and how Gio draws on Apple systems. `purego` (Ebitengine's way) gains nothing while
GLFW needs cgo. WebGPU through wgpu-native would give one renderer for Metal, Vulkan, OpenGL ES and
Direct3D, but brings a large native library and young Go bindings.

## How it fits together

<p align="center">
  <img alt="An interface (a draw2d.List, what Go UI draws) goes through the painter (overlay: quads of one atlas, plain Go), then to metal.FlatRenderer on macOS or opengl.FlatRenderer elsewhere; one window loop (window/desktop) serves both: GLFW events, drawing on demand, resizing" src="../images/metal-stack.svg" width="880">
</p>

| Layer | What it does |
|---|---|
| Go UI window | Chooses the backend: Metal on macOS, OpenGL elsewhere (`-backend` to force one) |
| `draw2d.List` | What an interface draws, the same for every backend |
| overlay painter | Turns the list into quads of two atlases, glyphs and pictures (plain Go, no OpenGL) |
| `metal.FlatRenderer` | Uploads the atlases and the quads, draws them, presents the drawable |
| `window/desktop` | Shared by both backends: GLFW events, drawing on demand, the resize follower |
| GLFW | Creates the window; with Metal it creates no OpenGL context (`NoAPI`) |

The painter lives in `overlay`, apart from every backend, and imports nothing from OpenGL, so
the Metal renderer uses it as it is.

## The flat renderer

`metal.FlatRenderer` has the same `Draw` as `opengl.FlatRenderer`; only the constructor differs,
as it puts its layer in a GLFW window made with no OpenGL context (`glfw.ClientAPI` = `glfw.NoAPI`):

```go
func NewFlatRenderer(window *glfw.Window, vsync bool, fonts overlay.Fonts) (*FlatRenderer, error)
func (renderer *FlatRenderer) Draw(list *draw2d.List, background draw2d.Color, width, height int, scale float32)
```

| Piece | Where |
|---|---|
| The window's `CAMetalLayer`, the pipeline, the atlases, instanced quads, the frame, captures | `backend/metal/flat_darwin.m` (Objective-C), `backend/metal/flat_darwin.go` (cgo) |
| Packing the painter's quads into instances | `backend/metal/instances.go`, with tests |
| The window's loop through Metal, and one-frame captures | `backend/metal/window_darwin.go` (`FlatWindow`) |
| The `metal.unavailable` code (`metal.Unavailable`), and a `FlatWindow` that returns it outside macOS | `backend/metal/errors.go`, `backend/metal/flat_other.go` |
| Choosing the backend: `Options.Backend`, `-backend automatic|metal|opengl`, falling back to OpenGL | Go UI's `window` |

How it differs from the OpenGL path, and why:

- **One instance per quad, 52 bytes** (screen, atlas and picture rectangles as floats, the colour
  in four bytes), drawn as a four-corner strip. The OpenGL path still sends six corners of eleven
  floats, 264 bytes.
- **Two drawables** (`maximumDrawableCount = 2`) instead of three: a window that draws on demand
  never queues more than one frame, and each drawable is a whole window of pixels.
- **A new atlas texture each time the atlas changes:** a frame still being drawn keeps reading the
  old one, and the atlas changes only when glyphs or corners are added. Pictures are uploaded by
  the area that changed.
- **The drawable can be read** (`framebufferOnly = NO`), as the backdrops' blur reads what was
  drawn; a small cost on every frame.
- **The low-power GPU** when a Mac has two: drawing an interface is light work.
- **Live resizing:** while the window is resized, the frame is drawn from GLFW's refresh callback
  and presented in the same transaction as the window (`presentsWithTransaction`), so nothing
  stretches.
- **Shaders compiled from source at start**, so building needs no Xcode, only the command-line
  tools; it costs a few milliseconds.

The immediate-mode `metal.Window` and `metal.Renderer` return `NotImplemented`: filling them in is
the author's decision.

## The 3D scene renderer

- **One plan, two backends.** What a frame draws is decided in `internal/sceneplan`, which makes
  no graphics calls: commands in order, culling, levels of detail, instance batches, the shadow and
  ground depth regions. `opengl.SceneRenderer` and `metal.SceneRenderer` draw the same plan.
- **Shaders translated one to one** (`backend/metal/scene_shaders.go`), compiled at start with
  precise maths. The noise behind the stars and clouds takes sines of large numbers, and fast maths
  would round them differently. The uniform blocks are mirrored in Go byte for byte, checked by
  tests on both sides.
- **A thin Objective-C layer** (`scene_darwin.m`): buffers, textures, pipelines, passes and draw
  calls; the logic stays in Go. A frame waits for the previous one, so buffers can be rewritten in
  place (a simulation moving instances).
- **Textures** (`backend/metal/scene_textures_darwin.go`) are uploaded once per picture and
  version, in RGBA8 as stored, with their smaller copies. They are turned linear in the shader by
  the power 2.2, as OpenGL does; an sRGB format would use another curve and filter in linear light.
  UVs go in a buffer of their own. Metal's samplers are declared in the shader. So the six ways of
  reading a texture (repeated, clamped or mirrored; smooth or sharp) are six samplers, and each
  draw names one. Written without a Mac: still to be built and looked at on one.
- **Shadings in libraries of their own** (`backend/metal/shading_pipelines_darwin.go`). A material
  whose `Shading.Sources.Metal` is set gets a library the first time it is drawn. The library is
  built from the scene shader's parts around its `surfaceShading` (and `displaced`), with three
  pipelines (opaque, blended, added). Its parameters go in a buffer of their own (`ShadingUniforms`, 128 bytes) and
  its data textures in RGBA32Float. A library that does not compile is drawn by the core's
  shading (`SceneRenderer.ShadingError`). Written without a Mac: still to be checked on one by
  `TestALavaShadingsLibraryCompiles`, `TestTheSceneShadersCompile` and the visor's
  `TestMetalDrawsTheSceneLikeOpenGL`.
- **Memoryless depth buffer** where the GPU allows it (Apple silicon): nothing reads it after the
  frame, so it takes no memory.
- **The viewer** chooses with `-backend` (Metal on macOS, falling back to OpenGL). The visor
  opens a built-in sample island (`-sample island`) and draws at a fixed time (`-time`), for
  captures that can be compared.

<table>
<tr><th width="50%">OpenGL</th><th width="50%">Metal</th></tr>
<tr>
<td><img alt="The sample island drawn through OpenGL" src="../images/backend-opengl.png"></td>
<td><img alt="The same frame drawn through Metal, alike to the eye" src="../images/backend-metal.png"></td>
</tr>
<tr><td colspan="2" align="center">The sample island at a fixed time (<code>-time 10</code>), captured through each backend with <code>-backend opengl</code> and <code>-backend metal</code>.</td></tr>
</table>

Measured with the sample island and an indoor scene of many models, 1280 × 800 on a high-density screen,
drawing every frame:

| | OpenGL | Metal |
|---|---|---|
| Captures | | differ only by rounding (1/255) and where two surfaces share a plane |
| Draw calls and triangles | 15 and 160 756 | the same |
| Processor per frame (benchmark) | 0.76 ms | **0.32 ms** |
| Processor, the viewer open | 17.5 % of a core | **11.4 %** |
| GPU busy | 52–73 % | 60–92 % (precise maths) |
| Memory | 305–322 MB | **214–230 MB** |

Not tested yet: sky images (panoramas and cube faces), a second screen, simulations that move
instances every frame.

## Measured

On a laptop with an Apple M4 and a 60 Hz screen, macOS 26, a 1280 × 800 window on a high-density
screen.

**Captures:** the register application captured through both backends differs in fewer than 1 %
of its pixels. It differs by at most 1/255 in a channel (the colour rounded to a byte), light and
dark. Go UI's `cmd/app` test `TestMetalDrawsLikeOpenGL` checks it.

**The register application, idle (drawing on demand):**

| | OpenGL | Metal |
|---|---|---|
| Memory (system footprint) | 93–102 MB | **66–70 MB** |
| Processor | 0 % | 0 % |

**A window whose content changes every frame for 20 seconds (60 frames a second), then stays
still** (a probe with 30 lines of text, `-continuous`):

| | OpenGL | Metal |
|---|---|---|
| Processor while changing | 13.6 % of a core | **9 %** |
| GPU while changing | 19–20 % | **12–16 %** |
| Memory while changing | 163 MB | **107 MB** |
| Memory once still | 109 MB | **60 MB** |

Most of the memory saved is the window's buffers and the driver's caches. OpenGL on macOS runs on
a translation layer over Metal, which keeps more buffers and caches of its own.

**Where a still window's memory goes.** An inventory application of about a dozen pages, after a
minute through all of them, on an Apple M4 with a 2560 × 1664 screen, measured with `footprint`:

| | Before | After mapping fonts and giving memory back when idle |
|---|---|---|
| Footprint | 84 MB (peak 133) | **71 MB** (peak 121) |
| The window's two drawables (IOSurface) | 31 MB | 31 MB |
| Go's memory (Untagged) | 28 MB | **15 MB** |
| The system's frameworks (Malloc) | 10 MB | 11 MB |
| The GPU's buffers (IOAccelerator) | 5 MB | 5 MB |

The two drawables are the floor of a Retina window: each is the whole window at four bytes a
pixel. What the program can still shape is Go's part. See `window/desktop`, which gives freed
memory back after three idle seconds, and the overlay guide, on mapped fonts.

---

[← All the documentation](../1-overview.md)
