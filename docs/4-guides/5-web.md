# 🌐 In a web browser

**Status:** a first step. The sample island and its labels draw in a browser
through WebGL2. Go UI interfaces run there too (see Go UI's `docs/7-platforms/1-web.md`). The desktop is
unchanged. What is still missing is listed at the end.

<p align="center">
  <img alt="The sample island in a browser: forests, the river, the harbour house and its label" src="../images/web-island.jpg" width="360">
</p>

```bash
GOOS=js GOARCH=wasm go build -tags smallfonts -o cmd/web-island/island.wasm ./cmd/web-island
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" cmd/web-island/
python3 -m http.server -d cmd/web-island 8080      # then open http://localhost:8080
```

Drag to turn around the island, drag with the right button to move, turn the wheel to come
closer.

The program is 8.0 MB, and the page says "Loading the island…" until it arrives. Python's
little server sends it as it is. A real host (GitHub Pages, nginx with gzip) compresses it to
about 2.2 MB. On a 10 Mbit/s line, that is the difference between six seconds and under two. A
test (`cmd/web-island/main_test.go`) keeps it so: it fails past 8.1 MB, or 2.2 MB compressed.

If the program cannot start, the page says why in place of the island. In a browser without
WebGL2 it says "Could not start: browser.webgl2-missing: this browser has no WebGL2". If it stops
later, the page says "Stopped:" and why. The pages call `browser.ShowWhyItStopped` with the error
or the panic's value. A frame that panics ends `browser.Run` with `browser.frame-panicked`. A
remake in `OnRestored` that panics ends it with `browser.remake-panicked`. The panic's stack goes
to the console.

The `smallfonts` tag builds in fonts cut to Latin-1 and about sixty icons, which is all the island
writes. Built without it, the program is 9.4 MB (2.8 MB compressed). It then draws any character the Go
fonts have and every Lucide icon (see *A smaller program* in [text and fonts](17-text-and-fonts.md#a-smaller-program)).

### Emoji

Labels and interfaces draw emoji in colour in a page, as on Android and the desktop. A page cannot
read the system's font files, so the browser draws each emoji for the overlay (see
[text and fonts](17-text-and-fonts.md#emoji)). `cmd/web-emoji` shows a few. Its text is Latin and its emoji
are the browser's. So it is built with `smallfonts` too, and looks the same from 7.1 MB instead of
8.6:

```bash
GOOS=js GOARCH=wasm go build -tags smallfonts -o cmd/web-emoji/emoji.wasm ./cmd/web-emoji
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" cmd/web-emoji/
python3 -m http.server -d cmd/web-emoji 8080      # then open http://localhost:8080
```

| Without the browser's help: question marks | Drawn by the browser |
|---|---|
| <img alt="Three labels whose emoji are all question marks" src="../images/browser-emoji-before.png" width="400"> | <img alt="The same three labels with a wave, a smiling face, a rocket, a red heart, a thumb up and a check mark in colour" src="../images/browser-emoji-after.png" width="400"> |

Emoji joined by U+200D (a family, a skin tone) still show as their parts, as everywhere else.

## What was already portable

Most of Go Renderer is plain Go and builds for WebAssembly as it is. That holds for the scene
(`scene`), the frame planning (`internal/sceneplan`), cameras (`camera`) and glTF loading (`gltf`).
It holds too for input (`input`), the 2D draw lists (`draw2d`) and the overlay painter with its
atlas and fonts (`overlay`). The overlay rasterises on the processor and embeds its fonts with
`go:embed`. Only three packages are tied to
the desktop, through GLFW and cgo: `opengl`, `window/desktop` and `viewer`.

So the browser needed three things: **a window** (a canvas and its events), **a loop** that does
not use GLFW, and **a renderer** that speaks WebGL2.

## How it fits together

<p align="center">
  <img alt="Your program, the same scene, camera and update function as on the desktop, runs in a canvas (browser: its events, requestAnimationFrame) or in a NativeActivity (android: its window, touches, a thread); both draw through gles, renderers written once in GLSL ES 1.00 over gles.Functions. The clock and update step are shared with the desktop (window)" src="../images/platforms.svg" width="880">
</p>

| Layer | What it does |
|---|---|
| Your program | The same scene, camera and update function as on the desktop |
| `browser` (js only) | The canvas, its events → `input.State`, `requestAnimationFrame`, WebGL2 |
| `gles` | `FlatRenderer` and `SceneRenderer`, in GLSL ES 1.00, over `gles.Functions` |
| `window` | The fixed-step clock, shared with `window/desktop` |
| `overlay`, `scene`, `camera`… | Unchanged |

### `gles`: renderers written once for OpenGL ES

Browsers draw with WebGL2 (OpenGL ES 3.0) and Android phones with OpenGL ES. So the renderers are
written once, in package `gles`, against a small interface, `gles.Functions`: about fifty calls
to make shaders, buffers and textures and to draw. Each platform implements it:

| Platform | Implementation |
|---|---|
| Browser | `browser.WebGL`, over the canvas's `WebGL2RenderingContext` through `syscall/js` |
| Android | `android.OpenGL`, direct calls into the phone's OpenGL ES ([on Android](6-android.md)) |
| Tests | a fake that records the calls, so the renderers are tested on any computer, without a display |

`gles.FlatRenderer` paints a `draw2d.List` on a plain background, with one draw call. It is
`opengl.FlatRenderer` too: the desktop draws it through OpenGL 4.1 (see [the overlay](3-overlay.md)).
`gles.SceneRenderer` draws a scene in its **simplest form**. It draws lit meshes with vertex
colours, instances, the light of the time of day (`Environment.Daylight`), fog and translucent
water. Over everything it draws the overlay. What a frame draws is still decided by
`internal/sceneplan`, so culling and levels of detail work as on the desktop.

**What the GPU holds is let go of.** A mesh or a picture the program no longer refers to is
deleted from the GPU: buffers, vertex array object and textures. That happens at the first frame
after the collector frees it. The planner holds a mesh it stopped meeting for one to two seconds
more. So a program that builds its terrain anew, or shows a new picture every second, keeps only
what it draws. The desktop renderer does the same for its meshes, textures and instance batches.
A renderer may be made again on a context that lives on (a page that swaps its scene for a flat
view). It calls `Release` on the old one, which deletes its programs, atlases and buffers too. A
lost context takes them with it. The
desktop's `opengl.SceneRenderer` has the same `Release`, for a renderer made again in a window
that stays open.

They use **only what OpenGL ES 2.0 has**, so the same code runs on any phone and in WebGL2. So
the shaders are GLSL ES 1.00 and the atlas is a `LUMINANCE` texture. Where they are
offered, vertex array objects are used too (`gles.VertexArrays`, which WebGL2 has). Each mesh's
vertices are described once and bound in one call a draw. So an unchanged frame of the island
makes 142 calls into the page instead of 204. Without them, each draw describes its vertices,
a handful of calls. The normal matrix is worked out on the processor (GLSL ES 1.00 has no
`inverse`). The fragment shaders ask for high precision only where the GPU has it
(`GL_FRAGMENT_PRECISION_HIGH`). A texture keeps its sampling, so a picture drawn both smooth and
sharp is two textures. That way a frame that only draws uploads and sets nothing.

A renderer asks its device what it can take (`Functions.Limits`) once, when it is made. It fits
what it uploads to the answer, never in a frame. A large mesh is drawn in pieces where the device
reads only 16-bit indices. A picture larger than the largest texture is shrunk to it. Each fit
is told once, as a warning with its code. What is fitted, what it costs and how to hear about it
are in [when the device is small](15-when-the-device-is-small.md).

OpenGL ES 2 cannot draw instances either, and a draw call per instance is far too slow on a phone.
The sample island's forest alone would be about a thousand. So each batch of instances the
planner hands over (a level of detail of a group of cells) becomes **meshes on the processor**.
Every copy is placed and tinted. Each mesh has 65,535 vertices at most, so they never need
pieces, and is made again only when the batch changes. True instancing, which WebGL2 and OpenGL ES
3 have, would save the memory of the copies, behind the same interface.

A material with its own shading (`Shading.Sources.OpenGLES`, GLSL ES 1.00) is drawn by a program
of its own. That program is built the first time it is drawn, as on the desktop
([a surface with its own shading](1-architecture.md#a-surface-with-its-own-shading)). Its data
textures are sent as half floats, which OpenGL ES 3 and WebGL2 can read
(`Limits.ReadsHalfFloatTextures`). On OpenGL ES 2 they read zeros. There is no ground depth map,
and the shader's time is `SceneRenderer.Seconds`, set by the program.

Each call is costly too: a browser crosses into JavaScript at each. So a renderer remembers what
each uniform holds and sends only values that changed. It switches the vertex attributes on once.

### `browser`: the canvas as a window

Package `browser` makes the canvas behave like a window: its size and density, input, the
clipboard and the loop. It also handles a page that takes the program away, and a WebGL context
the browser takes back. Each is in [the canvas as a window](18-the-canvas-as-a-window.md).

## Why this route

| Option | For | Against | Choice |
|---|---|---|---|
| Go, `GOOS=js GOARCH=wasm`, WebGL2 through `syscall/js` | The same compiler and standard library; `go:embed` and the fonts work; WebGL2 is in every browser; the same shaders as Android | A large file (below); each call into JavaScript has a small cost | **Chosen** |
| Go with WebGPU | A modern interface, close to Metal | Not in every browser yet; new shaders in WGSL; the hand-written `webgpu` package is the author's | Later |
| TinyGo | Much smaller files | Partial support for reflection and `go:embed`, which the fonts and the glTF loader use; a second compiler to keep working | Not now |
| Software rendering to a 2D canvas | No GPU needed | Far too slow for the scene | No |

**Size.** The island is an 8.0 MB `.wasm` file, about 2.2 MB compressed with gzip. Web servers
usually compress it on the fly. The fonts and icons are inside it, so the page loads nothing else.

## Testing

- `go test ./backend/gles ./window` on any computer tests the renderers against the fake. The
  shaders are GLSL ES 1.00 with nothing newer, an interface takes one draw call, and the atlas and
  meshes are uploaded only when they change.
- `GOOS=js GOARCH=wasm go test ./platform/browser ./backend/gles ./overlay` runs the tests under
  Node.js. They cover key, wheel and button mapping, and the overlay. There the overlay reads emoji
  from font files, as Node has no canvas. It needs `$(go env GOROOT)/lib/wasm` in the `PATH`.
- In a browser, the island was looked at in Chromium on macOS: turning, zooming and the idle check
  of [the loop](18-the-canvas-as-a-window.md). The emoji page was looked at in headless Chromium on
  Linux. Other browsers, phones and
  tablets have not been tried yet.

## Not yet

- The full scene renderer in WebGL2: shadows, the sky dome with stars and clouds, waves and tides,
  and wind. Textures, snow and the season's foliage tint are drawn already, as on the desktop. It is a translation of the desktop
  shaders to GLSL ES, a larger piece of work.
- True instanced drawing, so that very large forests do not cost a copy of each mesh.
- Data textures in 32-bit floats. WebGL2 filters half floats, which keep about three digits:
  a tide height of 1000.37 is read as 1000.5. Keep a shading's numbers small, or relative.
- Fetching a `.glb` from the page. `gltf.ReadScene` reads its bytes, but `browser` has no
  `fetch` for them yet. So a program brings its own (`syscall/js`) or embeds the file.
- The on-screen keyboard, and the system clipboard at any time.
- WebGPU, and smaller files with TinyGo.

---

[← All the documentation](../1-overview.md)
