# 🌐 In a web browser

**Status:** a first step. The sample island and its labels draw in a browser
through WebGL2, and Go UI interfaces run there too (see Go UI's `docs/7-platforms/1-web.md`). The desktop is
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

The program is 7.8 MB, and the page says "Loading the island…" until it arrives. Python's
little server sends it as it is; a real host (GitHub Pages, nginx with gzip) compresses it to
about 2.1 MB, which on a 10 Mbit/s line is the difference between six seconds and under two. A
test (`cmd/web-island/main_test.go`) keeps it so: it fails past 8 MB, or 2.2 MB compressed.
If the program cannot start, the page says why in place of the island: "Could not start:
browser.webgl2-missing: this browser has no WebGL2" in a browser without WebGL2. If it stops
later, the page says "Stopped:" and why. The pages call `browser.ShowWhyItStopped` with the error
or the panic's value. A frame that panics ends `browser.Run` with `browser.frame-panicked`, and
a remake in `OnRestored` that panics ends it with `browser.remake-panicked`; the panic's stack
goes to the console.
The `smallfonts` tag builds in fonts cut to Latin-1 and about sixty icons, which is all the island
writes; without it, the program is 9.2 MB (2.7 MB compressed) and draws any character the Go fonts
have and every Lucide icon (see *Smaller fonts* in the [overlay guide](3-overlay.md)).

### Emoji

Labels and interfaces draw emoji in colour in a page, as on Android and the desktop. A page cannot
read the system's font files, so the browser draws each emoji for the overlay (see the
[overlay guide](3-overlay.md)). `cmd/web-emoji` shows a few. Its text is Latin and its emoji
are the browser's, so it is built with `smallfonts` too and looks the same, from 7.1 MB instead of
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

Most of Go Renderer is plain Go and builds for WebAssembly as it is: the scene (`scene`), the
frame planning (`internal/sceneplan`), cameras (`camera`), glTF loading (`loaders`), input (`input`), the
2D draw lists (`draw2d`) and the overlay painter with its atlas and fonts (`opengl/overlay`, which
rasterises on the processor and embeds its fonts with `go:embed`). Only three packages are tied to
the desktop, through GLFW and cgo: `opengl`, `windowloop` and `viewer`.

So the browser needed three things: **a window** (a canvas and its events), **a loop** that does
not use GLFW, and **a renderer** that speaks WebGL2.

## How it fits together

<p align="center">
  <img alt="Your program, the same scene, camera and update function as on the desktop, runs in a canvas (browser: its events, requestAnimationFrame) or in a NativeActivity (android: its window, touches, a thread); both draw through gles, renderers written once in GLSL ES 1.00 over gles.Functions. The clock and update step are shared with the desktop (frameloop)" src="../images/platforms.svg" width="880">
</p>

| Layer | What it does |
|---|---|
| Your program | The same scene, camera and update function as on the desktop |
| `browser` (js only) | The canvas, its events → `input.State`, `requestAnimationFrame`, WebGL2 |
| `gles` | `FlatRenderer` and `SceneRenderer`, in GLSL ES 1.00, over `gles.Functions` |
| `frameloop` | The fixed-step clock, shared with `windowloop` |
| `overlay`, `scene`, `camera`… | Unchanged |

### `gles`: renderers written once for OpenGL ES

Browsers draw with WebGL2 (OpenGL ES 3.0) and Android phones with OpenGL ES. So the renderers are
written once, in package `gles`, against a small interface, `gles.Functions`: about fifty calls
to make shaders, buffers and textures and to draw. Each platform implements it:

| Platform | Implementation |
|---|---|
| Browser | `browser.WebGL`, over the canvas's `WebGL2RenderingContext` through `syscall/js` |
| Android | `android.GL`, direct calls into the phone's OpenGL ES ([on Android](6-android.md)) |
| Tests | a fake that records the calls, so the renderers are tested on any computer, without a display |

`gles.FlatRenderer` paints a `draw2d.List` on a plain background, with one draw call. It is
`opengl.FlatRenderer` too: the desktop draws it through OpenGL 4.1 (see [the overlay](3-overlay.md)). `gles.SceneRenderer` draws a scene in its **simplest form**: lit meshes
with vertex colours, instances, the light of the time of day (`Environment.Daylight`), fog,
translucent water and, over everything, the overlay. What a frame draws is still decided by
`internal/sceneplan`, so culling and levels of detail work as on the desktop.

**What the GPU holds is let go of.** A mesh or a picture the program no longer refers to is
deleted from the GPU, buffers, vertex array object and textures, at the first frame after the
collector frees it (the planner holds a mesh it stopped meeting for one to two seconds more), so
a program that builds its terrain anew or shows a new picture every second keeps only what it
draws. The desktop renderer does the same for its meshes and textures. A renderer made again on a
context that lives on (a page that swaps its scene for a flat view) calls `Release` on the old
one, which deletes its programs, atlases and buffers too; a lost context takes them with it. The
desktop's `opengl.SceneRenderer` has the same `Release`, for a renderer made again in a window
that stays open.

They use **only what OpenGL ES 2.0 has**, so the same code runs on any phone and in WebGL2. So
the shaders are GLSL ES 1.00 and the atlas is a `LUMINANCE` texture. Where they are
offered, vertex array objects are used too (`gles.VertexArrays`, which WebGL2 has): each mesh's
vertices are described once and bound in one call a draw, so an unchanged frame of the island
makes 142 calls into the page instead of 204. Without them, each draw describes its vertices,
a handful of calls. The normal matrix is worked out on the processor (GLSL ES 1.00 has no
`inverse`). The fragment shaders ask for high precision only where the GPU has it
(`GL_FRAGMENT_PRECISION_HIGH`), and a texture keeps its sampling, so a picture drawn both smooth
and sharp is two textures: a frame that only draws uploads and sets nothing.

A renderer asks its device what it can take (`Functions.Limits`) once, when it is made, and fits
what it uploads to the answer, never in a frame:

- a mesh is drawn with **16-bit indices** whenever every index fits, on every device, and with
  32-bit ones only where the device reads them;
- on a device that does not (an ES 2 GPU without `OES_element_index_uint`), a larger mesh is
  drawn **in pieces** whose indices fit; a translucent one keeps its triangles' order, which
  changes how it blends;
- a picture larger than the **largest texture** is shrunk to it, and is repeated and given its
  smaller copies by the size it was uploaded at;
- the overlay's atlas and pictures sheet grow no larger than it (`Painter.SetLargestTextureSide`),
  its 2D lights are drawn into a coarser picture of light when half the screen would not fit, and
  a backdrop over a frame larger than it is drawn **unblurred**, leaving the pixels under it as
  they are: the blur starts from a copy of the whole frame.

Each fit is told once per renderer, as a warning on `log/slog`'s default logger, with its code
(`gles.mesh-split`, `gles.picture-shrunk`, `gles.backdrop-unblurred`, `overlay.atlas-full`). A
program that wants them elsewhere sets its own logger with `slog.SetDefault`; the renderers have
no hook of their own for them.

OpenGL ES 2 cannot draw instances either, and a draw call per instance is far too slow on a phone
(the sample island's forest alone would be about a thousand). So each batch of instances the
planner hands over (a level of detail of a group of cells) becomes **meshes on the processor**,
every copy placed and tinted, of 65,535 vertices at most each (so they never need pieces), made
again only when the batch changes. True instancing, which
WebGL2 and OpenGL ES 3 have, would save the memory of the copies, behind the same interface.

Each call is costly too: a browser crosses into JavaScript at each. So a renderer remembers what
each uniform holds and sends only values that changed, and switches the vertex attributes on
once.

### `browser`: the canvas as a window

- **Size and density.** The canvas fills its place in the page; its drawing buffer is that size
  times `devicePixelRatio`, so text is rasterised at its real pixel size. As on the desktop, the
  cursor is in layout pixels (`WindowWidth`) and drawing in device pixels (`FramebufferWidth`).
- **Input.** Pointer events (mouse, pen and touch alike), the wheel and the keyboard fill an
  `input.State`. A finger is also the pointer, as on Android (`input.TouchPointer`), and every
  finger on the screen is listed in `State.Touches`, for gestures. Keys follow their place on the keyboard (`KeyboardEvent.code`), as GLFW's do,
  except + and -, which follow the character they write, as on the desktop, so they zoom on any
  layout; the places where the US layout has = and - are + and - only where they write them. A
  page learns what a key writes without Shift from the layout, where the browser tells it
  (`navigator.keyboard`, in Chromium), or from a press without Shift. Elsewhere a key first pressed
  with Shift is read by its place, which can differ from the desktop: the Spanish + key reads as
  ] and its ' key as -, until each is pressed once without Shift. Typed characters come from `KeyboardEvent.key`. Control or Command makes a shortcut that
  types nothing, but Control with Alt is AltGr, as browsers on Windows report it, and types its
  "@" or "€". The canvas takes the focus when pressed, and lets go of held keys when it loses it.
  On a Mac a key let go while Command is held sends no keyup, so letting go of Command also lets go
  of the keys pressed while it was held. A mouse button pressed or let go while another is held arrives
  only in the event's `buttons`, which the canvas follows, so a right click inside a left drag
  works as on the desktop; a drag that began outside the canvas presses nothing.
- **The wheel.** Browsers count a turn of the wheel in different units: most in pixels,
  Firefox in lines of text, and a wheel event may come in whole pages. A program should not care which, so every
  unit becomes the input's notches, as GLFW reports them: 100 pixels to a notch
  (`input.PixelsPerScrollLine`), three lines to one, and a page is one screen, the window's
  `innerHeight` (the canvas's height if the window does not say, 600 pixels if neither has a
  size yet), whatever element the pointer is over, as the UI Events standard defines it.
- **Locking the pointer.** `State.LockCursor(true)` locks the pointer to the canvas through the
  Pointer Lock API, as the desktop's `CursorLock` disables GLFW's cursor: the pointer disappears,
  and its movement (`movementX`, `movementY`) moves the cursor on past the canvas's edges, so a
  camera turned by the mouse reads the same `CursorDeltaX`. Two things differ from the desktop.
  A browser locks the pointer only while the page answers a press or a key, so a lock asked for
  in an update comes at the next click; and Escape always ends it, after which `CursorLocked()`
  turns false, as `Fullscreen()` does when the person leaves the whole screen. A browser that
  refuses the lock (a sandboxed frame, a request right after Escape) is told once on
  `log/slog`'s default logger as `browser.cursor-lock-refused`, and the pointer stays free.
- **Clipboard.** Copied text is kept by the page and offered to the system clipboard; pasting takes
  what the browser's paste event brings. Reading the system clipboard at any other time needs a
  permission, so it is not done.
- **The loop.** `browser.Run` is `windowloop.Run`'s twin: the same fixed-step clock
  (`frameloop`, shared by both), the same drawing on demand. It asks for an animation frame only
  when something happens (an event, a size change, `RequestFrame`, `browser.Wake`), so a page left
  alone draws no frames at all. Each frame steps with `frameloop.StepFrame`, so a program's pace
  follows the clock whatever the screen's rate. When the mouse leaves the canvas with no button
  held, the pointer goes off it, so nothing stays hovered; a drag, which the canvas captured, goes
  on.
- **Inside a page's own application.** A program can be one screen of a larger web application,
  drawing in a canvas the page gives it (`Options.Canvas` in Go UI). When the page takes that screen
  away, it asks the program to stop (`browser.Stop`): `Run` returns after one more frame, and every
  listener the canvas added (the document's paste among them) and its size observer come off the
  page, so nothing calls into a program that has exited. Opening the screen again starts the
  program again.
- **A context the browser takes away.** A browser may take the WebGL context back (a GPU reset, a
  phone that put the tab aside, too many contexts on one page), and gives it back only to a page
  that asks. The canvas asks. Every shader, buffer and texture made before is gone by then, so
  `WebGL.OnRestored` sets what makes the program's renderers again; the island and the emoji page
  remake theirs. A program that sets nothing has its page reloaded instead: it draws again, but
  starts over. A renderer made while the context is lost (lost again during the remake, or
  already lost when the page opened) fails with `gles.shader-not-compiled`, saying the context
  is lost; the next time the context comes back, `OnRestored` runs again.

## Why this route

| Option | For | Against | Choice |
|---|---|---|---|
| Go, `GOOS=js GOARCH=wasm`, WebGL2 through `syscall/js` | The same compiler and standard library; `go:embed` and the fonts work; WebGL2 is in every browser; the same shaders as Android | A large file (below); each call into JavaScript has a small cost | **Chosen** |
| Go with WebGPU | A modern interface, close to Metal | Not in every browser yet; new shaders in WGSL; the hand-written `webgpu` package is the author's | Later |
| TinyGo | Much smaller files | Partial support for reflection and `go:embed`, which the fonts and the glTF loader use; a second compiler to keep working | Not now |
| Software rendering to a 2D canvas | No GPU needed | Far too slow for the scene | No |

**Size.** The island is a 7.8 MB `.wasm` file, about 2.1 MB compressed with gzip, which web
servers usually do on the fly. The fonts and icons are inside it, so the page loads nothing else.

## Testing

- `go test ./gles ./frameloop` on any computer: the renderers against the fake (shaders are
  GLSL ES 1.00 with nothing newer, one draw call for an interface, the atlas and meshes uploaded only when they
  change).
- `GOOS=js GOARCH=wasm go test ./browser ./gles ./opengl/overlay` runs the tests under Node.js
  (key, wheel and button mapping, and the overlay, which reads emoji from font files there, as
  Node has no canvas); it needs `$(go env GOROOT)/lib/wasm` in the `PATH`.
- In a browser: the island, turning and zooming, and the idle check above, were looked at in
  Chromium on macOS; the emoji page in headless Chromium on Linux. Other browsers, phones and
  tablets have not been tried yet.

## Not yet

- The full scene renderer in WebGL2: shadows, the sky dome with stars and clouds, waves and tides,
  wind and snow (textures are drawn already, as on the desktop). It is a translation of the desktop shaders to GLSL ES, a larger piece of
  work.
- True instanced drawing, so that very large forests do not cost a copy of each mesh.
- Fetching a `.glb` from the page: `loaders.ReadScene` reads its bytes, but `browser` has no
  `fetch` for them yet, so a program brings its own (`syscall/js`) or embeds the file.
- The on-screen keyboard, and the system clipboard at any time.
- WebGPU, and smaller files with TinyGo.

---

[← All the documentation](../1-overview.md)
