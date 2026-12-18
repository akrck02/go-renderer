# 🧰 Graphics drivers and other platforms

This page is for anyone whose graphics driver refused the renderer, or whose program runs in a
browser, on a phone, in a headset or on the Nintendo 3DS. Find the message you see, and read the
fix under it.

## When the graphics driver says no

### `…shader-not-compiled`, `…program-not-linked` or `opengl.framebuffer-incomplete`

The driver refused one of the renderer's own shaders or targets (`opengl.`, `gles.` or
`metal.`). It is a bug in Go Renderer or in the driver, not in your program. Update the driver,
or try Mesa's software one, and open an issue with the whole message: it carries the driver's
log.

In a browser, `gles.shader-not-compiled: the WebGL context is lost` is not a bug: the browser had
taken the context away when the renderer was made. Make it again in `WebGL.OnRestored`, which runs
when the browser gives the context back (see the [web guide](../4-guides/5-web.md)).

### `browser.frame-panicked` or `browser.remake-panicked`

An update step or drawing panicked in a browser (`frame-panicked`). Or the function given to
`WebGL.OnRestored` panicked as it made the renderers again (`remake-panicked`). Either way,
`browser.Run` ended with the panic's value.
The browser's console has the panic's stack, which names the line. If the value says
"JavaScript error", a WebGL call threw: the browser's GPU process may have gone, and reloading
the page brings it back.

### `metal.unavailable`

Metal would not start: a Mac without a Metal device (an old one, or a virtual machine). Use
OpenGL: `go run ./cmd/visor -backend opengl …`.

### `metal.window-not-opened`

GLFW would not start or open the window for Metal, most often because the program runs without
a desktop session (over SSH, for example). Run it from a terminal on the Mac's own desktop.

### `opengl.not-implemented`, or `software.`, `vulkan.`, `metal.`, `webgpu.not-implemented`

The immediate-mode `Renderer` contract is most complete in OpenGL, and even there polygons and
pictures are not drawn yet. The other backends are stubs, to be built later (see the
[roadmap](../6-project/2-roadmap.md)). Use `opengl`, or the scene renderers.

## Other platforms

### In a browser: `build constraints exclude all Go files in …/backend/opengl`

`backend/opengl`, `window/desktop` and `viewer` need GLFW, which does not exist in a browser. A web
page uses `browser` and `backend/gles` instead; see [in a web browser](../4-guides/5-web.md). The
CI builds every package a page can use with `GOOS=js GOARCH=wasm`, vetting or testing each.

### In a browser: `browser.canvas-not-found` or `browser.webgl2-missing`

`OpenCanvas` found no canvas with the id it was given (or no canvas at all, for an empty id):
check the page's `<canvas id="…">`. A browser without WebGL2 is old, or has it switched off (some
locked-down or remote desktops); try another browser.

### In a browser: `WARN browser.cursor-lock-refused`

The program asked to lock the pointer (`LockCursor`), and the browser said no. Either the page
runs in a sandboxed frame without `allow-pointer-lock`, or it asked again within a second of the
person pressing Escape, which browsers refuse. The program goes on with a free pointer; the next
click asks again. In a frame, add `allow-pointer-lock` to its `sandbox`.

### Android: `ld: cannot find -llog`, or the app closes at once

An Android program is a shared library built with the NDK's compiler for each architecture, with
`CGO_ENABLED=1 GOOS=android` and `-buildmode=c-shared`. The whole command, and the 16 KB alignment
recent phones need, are in [on Android](../4-guides/6-android.md#building).

### Android: `android.video-not-opened`

The phone's decoders cannot open the film: a format it does not play, or a damaged file. The
message carries what Android said. MP4 with H.264 plays on every phone.

### Headsets: `android.headset-context-not-made`

The drawing thread `android.RunHeadset` starts could not get its OpenGL ES 3 context: the device's
driver refused it. Open an issue with the message. The session's own codes (`openxr.…`) are
[Go for Meta Quest](https://github.com/akrck02/go-meta-quest/blob/main/docs/4-openxr.md#when-something-fails)'s,
where the OpenXR session lives now; the drawing side is in [headsets](../4-guides/14-headsets.md).

### The Nintendo 3DS: `unknown target nintendo3ds`

The 3DS build needs a TinyGo with the `nintendo3ds` target (a separate fork, not upstream TinyGo)
and devkitPro's libctru and citro3d. See [on the Nintendo 3DS](../4-guides/8-3ds.md#building).

### The Nintendo 3DS: `nintendo3ds.out-of-linear-memory` and friends

- **`nintendo3ds.out-of-linear-memory`:** the GPU's memory is full. Fewer or smaller meshes and
  textures; what is not drawn for 60 frames is let go of by itself.
- **`nintendo3ds.texture-loses-transparency`:** `CheckTexture` found a texture with see-through
  pixels asked for in a format without opacity (RGB565 or ETC1). It is drawn in RGBA8 anyway; ask
  for that, or give a picture without see-through pixels.
- **`nintendo3ds.invalid-vertices`:** a list of values that does not make whole vertices. Its
  length may not be a multiple of the values per vertex, the sum of `NewVertexBuffer`'s sizes (7
  for `{3, 4}`, a position and a colour). Or there are no values or no sizes. Check how the list
  is filled: one vertex's values are usually missing at its end.
- **`nintendo3ds.invalid-shader`:** `LoadShader` was given an empty `.shbin`, or one citro3d cannot
  read. Build it again with devkitPro's `picasso`, and check that the file is embedded whole.
- **`nintendo3ds.lights-unlit`:** reported once when there is no room in the GPU's memory for the
  2D lights' textures. Lists are drawn without their lights from then on: the
  textures are not tried for again, because each try allocates and a frame should not. Make room
  before the first list with lights is drawn: fewer or smaller textures and meshes, or draw a
  list with lights early, before the scene fills the memory. On the 3DS the overlay's images
  stay within the largest texture (1024 pixels a side); more than fits is
  `overlay.atlas-full`, on [messages while it runs](2-messages-while-it-runs.md).
- **`nintendo3ds.flat-unpainted`:** reported once for each `FlatRenderer` when there is no room
  in the GPU's memory for what it paints. If it is a list's corners or its lights' corners, the
  atlas's texture or the rectangles' indices, the list is not painted. If it is the pictures'
  texture, the list is painted without its pictures. Each frame tries again, a list that has not
  changed included, so it comes back once memory is freed. Make room as for
  `nintendo3ds.lights-unlit`: fewer or smaller textures and meshes, or paint the interface before
  the scene fills the memory.
- **`nintendo3ds.screen-not-opened`:** citro3d could not prepare the screen. Try the program in
  the Azahar emulator, and open an issue with what it prints.

## Still stuck?

Open an issue with the command you ran, the whole message, your system, and what
`go version` and `glxinfo -B` print.
