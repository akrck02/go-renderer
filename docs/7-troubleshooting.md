# 🧰 Troubleshooting

This page is for anyone whose build, window or program does not work. Find the message you see,
and read the fix under it. Every error of the library starts with its code (`opengl.…`,
`loaders.…`), so searching this page for the code finds it.

## Building

### `fatal error: GL/gl.h`, `X11/Xlib.h` or `wayland-client.h`: No such file or directory

The window goes through GLFW, which cgo compiles from C. C needs the headers of OpenGL, X11 and
Wayland, and Go needs a C compiler. On Debian or Ubuntu:

```sh
sudo apt install gcc libgl1-mesa-dev xorg-dev libwayland-dev libxkbcommon-dev
```

Fedora's packages are in [get started](2-get-started.md). The first build compiles GLFW, so it
takes a minute; later ones are quick.

### `cgo: C compiler "gcc" not found`, or `build constraints exclude all Go files`

cgo is off, or there is no C compiler. Install one (`gcc`, or Xcode's command line tools on macOS
with `xcode-select --install`) and check that `go env CGO_ENABLED` prints `1`.

Packages that need no window (`scene`, `draw2d`, `input`, `gltf`, `backend/gles`, `overlay`) build
without cgo. Only `backend/opengl`, `window/desktop`, `viewer`, `backend/metal` (on macOS),
`cmd/visor` and `cmd/triangle` need it.

### Warnings on macOS: `'glClear' is deprecated`, `MTLStorageModeManaged is deprecated`

They are warnings, not errors: the program still builds and runs.

- **OpenGL** has been deprecated on macOS since 2018. Every OpenGL call warns when GLFW and
  go-gl compile. On a Mac, the viewer draws through Metal by default; see
  [Metal](4-guides/7-metal.md).
- **Metal**: newer SDKs (macOS 27) mark `MTLStorageModeManaged` as deprecated. Only reading a frame
  back uses it (`backend/metal/readback_darwin.h`), and only on Intel Macs, which need it; Apple
  silicon uses shared memory. The file silences the warning, so you should not see it; if you do,
  the build is still fine.

## Opening a window

### `opengl.window-not-opened: starting GLFW: PlatformUnavailable`

There is no display to open the window on: no desktop session, or `DISPLAY` and
`WAYLAND_DISPLAY` are both unset (a server, a container, an SSH session). Run it on the desktop,
or under Xvfb, as below. To make a picture without a window at all, the visor's `-capture` still
needs one; Xvfb gives it.

### `opengl.window-not-opened: … VersionUnavailable`, or `GLX: Failed to create context`

The renderer asks for **OpenGL 4.1, core profile**. The graphics driver offers less. Check what it
offers:

```sh
glxinfo -B | grep "core profile version"
```

Update the driver, or use Mesa's software one (`LIBGL_ALWAYS_SOFTWARE=1`), which gives 4.5 on
any computer, slowly. In a virtual machine, turn on 3D acceleration. `opengl.context-not-started`
is the same story one step later: the window opened, but OpenGL's functions would not load in it.

### A blank or black window, or `GLX extension not found`, under Xvfb

Xvfb is a display with no screen, for servers and CI. It draws OpenGL only through Mesa's GLX.
Install Mesa's drivers, then try again:

```sh
sudo apt install xvfb libgl1-mesa-dri
xvfb-run go run ./cmd/visor -sample island -capture island.png
```

`-capture` draws one frame into a picture and exits: no need to look at the window.

### On Wayland: the window has no title bar, or opens on X11 instead

GLFW 3.4 can talk to Wayland directly: it prefers Wayland when `WAYLAND_DISPLAY` is set and its
Wayland support was built, and X11 otherwise. Some Wayland desktops (GNOME among them) draw no
title bar for such windows. To run under X11 through XWayland instead, unset the variable for one
run, or build without Wayland support:

```sh
env -u WAYLAND_DISPLAY go run ./cmd/visor -sample island
go run -tags x11 ./cmd/visor -sample island
```

On a dense screen the window keeps its size either way. On X11 a window is measured in pixels, so
it opens as many times larger as the screen's scale (`Xft.dpi`, which GNOME sets when XWayland
scales natively), and its size and the cursor reach the program in layout pixels, as they do on
Wayland and macOS.

### `windowloop.not-on-main-thread: the window loop must run on the main thread`

Only macOS gives a window its events on the program's first thread alone, so only macOS checks
it and only there does this code appear: Linux and Windows give a window its events on whichever
thread opened it. Lock the first thread in package `main` anyway, so the program also runs on a Mac:

```go
func init() { runtime.LockOSThread() }
```

## Messages while it runs

### `visor.unknown-sample: "desert"`

`-sample` names a scene built into the visor, and there are two: `island` and `night`. The visor
exits with code 2. Pick one of them, or give a file instead: `go run ./cmd/visor island.glb`.

### `visor.no-scene`: the visor prints only its usage

The visor opens one scene file, or a sample named with `-sample`, and was given neither. It
prints its usage, not the code, and exits with code 2. Name one file:
`go run ./cmd/visor island.glb`, or `go run ./cmd/visor -sample island`.

### `visor.extra-arguments: -walk`

Something came after the scene: a second file, a file beside `-sample`, or a flag after the file.
Go reads flags only up to the first argument that is not one, so in `visor island.glb -walk` the
`-walk` is one more file. The words name what was left over; the visor exits with code 2. Put the
flags first and name one scene: `go run ./cmd/visor -walk island.glb`.

### `visor.invalid-flag: flag provided but not defined: -scene.glb`

A file whose name starts with `-` is read as a flag. When the file is there, the visor says so
under the error; put `--` before it, which ends the flags: `go run ./cmd/visor -- -scene.glb`
(or name it `./-scene.glb`).

### `visor.invalid-flag: invalid value "0" for flag -width: viewer.not-positive: "0"`

`-width`, `-height` and `-benchmark` count pixels or frames, so they take a whole number above
zero. The visor prints its usage and exits with code 2. Give a positive number, or leave the flag
out for its default. A side wider than 16384 pixels is `viewer.too-large` instead: OpenGL 4.1
promises framebuffers that wide, and X11 ends a program that asks for much more (`BadValue`).
An unknown flag gives `visor.invalid-flag` alone. Its cousins are `viewer.invalid-point` (`-look-at` wants two finite numbers,
`x,z`), `viewer.not-finite` (`-sun-elevation`, `-pitch`, `-zoom` and the other number flags take
no `NaN` or `Inf`, which would keep the view moving forever) and `viewer.unknown-backend` (`-backend` takes `opengl`, `metal` or `automatic`).

### `visor.profile-not-started: …/cpu.out: open …: no such file or directory`

`-cpu-profile` writes a profile of the processor to the file it names, and the file could not be
created: its folder does not exist, or you may not write there. The visor exits with code 1. Make
the folder first, or name a file in one you can write to.

### `loaders.declares-too-much: the instances of a node`

The file asks for more memory than its size makes sense of: what the loader builds from it may
take 64 bytes for each byte of the file and its buffers, and at least 256 MiB. The message names
what asked for too much: `the instances of a node`, `accessor 3`, `a copy of accessor 3`,
`transformed UVs of accessor 3`, `the detail levels of mesh 0` (every primitive of a mesh gets
its whole `detail` list), `the points of accessor 3` (`LoadModel` gives every primitive points of
its own), `the pixels of texture picture in buffer view 2` or `the pixels of sky image night.png`
(a picture counts what `draw2d.DecodingBytes` says decoding it takes, from its header, before it
is decoded: 4 bytes a pixel for an 8-bit colour PNG, more for grey, a palette, 16-bit colour or
a JPEG), `the nodes for the other primitives of node 4` (a node showing a mesh of several
primitives gets a child node for each primitive but its first, so every node showing the mesh
multiplies them) or `the nodes` (each
node counts what the loader keeps for it, about 300 bytes, though `{},` writes one in three bytes). A real model never
grows that much; a broken export or a hostile file (a kilobyte declaring millions of instances of
zeros) does. Export the file again; if it is real and still refused, open an issue with it.

### `loaders.extension-required: KHR_draco_mesh_compression`

The file lists in `extensionsRequired` an extension the loader does not read, here Draco
compression, so its meshes could not be read; glTF says such a file must not be loaded. The
loader reads `KHR_mesh_quantization`, `EXT_mesh_gpu_instancing` and `KHR_texture_transform`.
Export the file again without the extension (Blender: untick *Compression*). `LoadModel` also
refuses a `KHR_mesh_quantization` file this way, as it reads no nodes: load it with `LoadScene`.

### `draw2d.picture-too-large: 50000 × 50000 pixels`

A picture (a texture, a sky, one you decode with `draw2d.DecodeImage`) declares more than
16,384 × 16,384 pixels, the largest most graphics chips hold. It is refused from its header,
before its pixels are made. Save it smaller: a larger one would be shrunk to fit anyway. Under the
loader it comes as `loaders.image-not-decoded`.

### `WARN loaders.vertex-not-finite: a vertex's position is not a number or is infinite, …`

A warning, printed once for the file, which is still read: some vertices are NaN or infinite, a
broken export. The cameras frame the rest; what the chip draws of those triangles is up to it.
Export the model again.

### `WARN gles.picture-shrunk: a picture was larger than the device's largest texture, …`

The rest of these messages are warnings, not errors: each one is printed once per renderer, and
the frame still draws. This one means a picture was wider or taller than the graphics chip can
hold, so it was shrunk to fit, and looks softer. Give pictures at the size they are drawn: a
phone's or a browser's chip may hold far fewer pixels a side than a desktop's.

### `WARN gles.mesh-split: a mesh had more vertices than the device's indices can number, …`

Some devices number vertices only with 16 bits, so a mesh of more than 65,535 vertices is drawn in
pieces. It looks the same and costs a little more. There is nothing to fix; to avoid the split,
keep meshes under that size.

### `WARN gles.backdrop-unblurred: the frame was larger than the device's largest texture, …`

A frosted backdrop blurs a copy of the frame, and the frame was bigger than the chip's largest
texture, so the backdrop is drawn clear instead. Draw a smaller frame, or accept the clear glass.

### `WARN overlay.atlas-full: the overlay's images are full at the device's largest texture, …`

The overlay keeps its letters and pictures in one image, and it has grown as large as the chip
allows, and letting go of what earlier frames drew did not make room: what is on screen needs
more than it holds, so some text or pictures are not drawn. Show fewer or smaller pictures, or
fewer text sizes, at once.

### `WARN overlay.glyph-too-large: a font's glyph is far larger than the size it is drawn at, …`

A font says how large each of its letters is, and one of the fonts drawing your text (yours, or
a system font standing in for a character yours lack) says a letter is more than eight times the
text's size across. No real font's letters are, so the file is broken or made to harm: drawn,
one such letter could take gigabytes. The overlay leaves it out and keeps its place in the line.
Find which font draws the missing character and replace or remove the file.

Why each one happens, and what it costs, is in [when the device is
small](4-guides/15-when-the-device-is-small.md).

## Files a program reads

### `loaders.file-not-read`, `loaders.invalid-gltf` or `loaders.unsupported-accessor`

The visor prints these after `visor.scene-not-loaded: <path>:`, and exits with code 2.

- **`loaders.file-not-read`:** the scene, or a buffer or picture it names beside it, could not be
  opened: a wrong path, or a `.gltf` moved without its `.bin`. Check the path the message gives.
- **`loaders.not-a-file`:** the path names a folder, a device (`/dev/zero`), a pipe or a socket,
  not a file. A device or a pipe could be read forever, so the loader does not open it.
- **`loaders.nodes-too-deep`:** the file's nodes are nested more than 1,024 levels deep, each
  the child of the one before. A skeleton is a few dozen joints deep; a deeper tree is a broken
  export, or a file made to take the program's memory. Export it again with fewer levels.
- **`loaders.file-too-large`:** a file, or the content given to `ReadScene`, is over 2 GiB, more
  than the loader reads whole. No real scene is that big; check that the path names the file you
  meant, or that the reader ends.
- **`loaders.invalid-gltf`:** the file is not glTF 2.0, or breaks one of its rules (a chunk cut
  short, an index past the vertices, a node in a loop); the message says which. Export it again,
  as a binary `.glb`. The rules are listed in [glTF extras](4-guides/4-gltf-extras.md).
- **`loaders.unsupported-accessor`:** the file stores some values as a kind the loader does not
  read (a 2 × 2 or 3 × 3 matrix, or an unknown number type); the message names it. Export again
  with the exporter's default settings.

### `waterfile.invalid-tide`

A file read with `waterfile.NewReader()` describes a sea whose tide (the water's `variation`
extras) cannot be read: its `columns` or `rows` are not whole numbers from 1 on, an accessor it
names is missing, a grid does not hold one height per cell, or its area from `minimum` to
`maximum` has no width or no depth. The message says which; the
layout is in [glTF extras](4-guides/4-gltf-extras.md). Export the tide again, `rows × columns`
heights in each of `inPhase` and `inQuadrature`.

### `loaders.named-file-refused`

A scene given to `ReadScene` as bytes (downloaded, embedded in the program) names a buffer, a
picture or a sky image in a file; the message names it. Nobody chose those bytes on this disk and
they have no folder of their own, so the loader reads no file they name, wherever the name leads:
it would otherwise open files in whatever folder the program runs in. Either open the scene with
`LoadScene`, if it is a file you chose, or export it as a binary `.glb`, which carries its buffers
and pictures inside.

### `draw2d.image-not-decoded`, `svg.not-an-svg` or `svg.bad-path`

A picture that is not a PNG, JPEG or GIF, or is damaged, or declares a side of 0 pixels (`draw2d.image-not-decoded`; under the
loader, `loaders.image-not-decoded`, which a GIF gets too: glTF's pictures are PNG or JPEG); a document that is not XML with `<svg>` at its root; a path
whose `d` breaks SVG's grammar. Open the file in another program to see whether it is whole, and
save it again.

`svg.too-deep` is a document whose elements are nested more than 1,024 deep, one inside
another: icons nest a few groups. `svg.too-many-steps` is a document whose shapes hold over a million steps (lines, curves, moves)
together. An icon holds thousands; a long path painted again by thousands of `<use>` elements
reaches that. Simplify the drawing, or draw the repeated shape once.

### `draw2d.invalid-colour`

`draw2d.ParseHex` takes a colour as on a web page, `#rrggbb`, `#rrggbbaa` or `#rgb`: `#2563eb`,
not `2563eb` or `blue`. `draw2d.MustHex` panics with the same error, as it is meant for colours
written in the program.

### `opengl.frame-not-saved`, `metal.frame-not-saved` or `metal.nothing-captured`

`-capture` drew the frame but could not write it (its folder does not exist, or you may not
write there), or, in Metal, the capture drew nothing. Name a file in a folder you can write to;
for Metal, try `-backend opengl` and open an issue.

### `overlay.font-not-read` or `overlay.system-font-not-found`

A font given in `overlay.Fonts` is not a TrueType or OpenType file, or one x/image cannot read (a
few CJK fonts put a table off the four-byte boundary it asks for); or `SystemFonts` found none of
the interface fonts it knows on this computer. The Go fonts still draw in the second case; in the
first, give a `.ttf`, `.otf` or collection (`.ttc`, of which the first font is drawn with).
`SystemFonts` hands out only fonts a painter reads, passing over a file it cannot for the next
one, and of a collection fontconfig names, the font it means.

### `overlay.font-missing`

The program was built with the `ownfonts` tag, which builds in no text font, and gave no
`overlay.Fonts.Regular` to draw text with. Give one (the system's, through `SystemFonts`, or a
file of the program's), or build without the tag.

## When the graphics driver says no

### `…shader-not-compiled`, `…program-not-linked` or `opengl.framebuffer-incomplete`

The driver refused one of the renderer's own shaders or targets (`opengl.`, `gles.` or
`metal.`). It is a bug in Go Renderer or in the driver, not in your program. Update the driver,
or try Mesa's software one, and open an issue with the whole message: it carries the driver's
log.

In a browser, `gles.shader-not-compiled: the WebGL context is lost` is not a bug: the browser had
taken the context away when the renderer was made. Make it again in `WebGL.OnRestored`, which runs
when the browser gives the context back (see the [web guide](4-guides/5-web.md)).

### `browser.frame-panicked` or `browser.remake-panicked`

An update step or drawing panicked in a browser (`frame-panicked`), or the function given to
`WebGL.OnRestored` did as it made the renderers again (`remake-panicked`), and `browser.Run` ended
with the panic's value.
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
[roadmap](6-project/2-roadmap.md)). Use `opengl`, or the scene renderers.

## Other platforms

### In a browser: `build constraints exclude all Go files in …/backend/opengl`

`backend/opengl`, `window/desktop` and `viewer` need GLFW, which does not exist in a browser. A web
page uses `browser` and `backend/gles` instead; see [in a web browser](4-guides/5-web.md). The CI
vets every package a page can use with `GOOS=js GOARCH=wasm`.

### In a browser: `browser.canvas-not-found` or `browser.webgl2-missing`

`OpenCanvas` found no canvas with the id it was given (or no canvas at all, for an empty id):
check the page's `<canvas id="…">`. A browser without WebGL2 is old, or has it switched off (some
locked-down or remote desktops); try another browser.

### In a browser: `WARN browser.cursor-lock-refused`

The program asked to lock the pointer (`LockCursor`), and the browser said no: the page runs in a
sandboxed frame without `allow-pointer-lock`, or it asked again within a second of the person
pressing Escape, which browsers refuse. The program goes on with a free pointer; the next click
asks again. In a frame, add `allow-pointer-lock` to its `sandbox`.

### Android: `ld: cannot find -llog`, or the app closes at once

An Android program is a shared library built with the NDK's compiler for each architecture, with
`CGO_ENABLED=1 GOOS=android` and `-buildmode=c-shared`. The whole command, and the 16 KB alignment
recent phones need, are in [on Android](4-guides/6-android.md#building).

### Android: `android.video-not-opened`

The phone's decoders cannot open the film: a format it does not play, or a damaged file. The
message carries what Android said. MP4 with H.264 plays on every phone.

### Headsets: `android.headset-context-not-made`

The drawing thread `android.RunHeadset` starts could not get its OpenGL ES 3 context: the device's
driver refused it. Open an issue with the message. The session's own codes (`openxr.…`) are
[Go for Meta Quest](https://github.com/akrck02/go-meta-quest/blob/main/docs/4-openxr.md#when-something-fails)'s,
where the OpenXR session lives now; the drawing side is in [headsets](4-guides/14-headsets.md).

### The Nintendo 3DS: `unknown target nintendo3ds`

The 3DS build needs a TinyGo with the `nintendo3ds` target (a separate fork, not upstream TinyGo)
and devkitPro's libctru and citro3d. See [on the Nintendo 3DS](4-guides/8-3ds.md#building).

### The Nintendo 3DS: `nintendo3ds.out-of-linear-memory` and friends

- **`nintendo3ds.out-of-linear-memory`:** the GPU's memory is full. Fewer or smaller meshes and
  textures; what is not drawn for 60 frames is let go of by itself.
- **`nintendo3ds.texture-loses-transparency`:** `CheckTexture` found a texture with see-through
  pixels asked for in a format without opacity (RGB565 or ETC1). It is drawn in RGBA8 anyway; ask
  for that, or give a picture without see-through pixels.
- **`nintendo3ds.invalid-vertices`:** a list of values that does not make whole vertices: its
  length is not a multiple of the values per vertex, the sum of `NewVertexBuffer`'s sizes (7 for
  `{3, 4}`, a position and a colour), or there are no values or no sizes. Check how the list is
  filled: one vertex's values are usually missing at its end.
- **`nintendo3ds.invalid-shader`:** `LoadShader` was given an empty `.shbin`, or one citro3d cannot
  read. Build it again with devkitPro's `picasso`, and check that the file is embedded whole.
- **`nintendo3ds.lights-unlit`:** reported once when there is no room in the GPU's memory for the
  2D lights' textures. Lists are drawn without their lights from then on: the
  textures are not tried for again, because each try allocates and a frame should not. Make room
  before the first list with lights is drawn: fewer or smaller textures and meshes, or draw a
  list with lights early, before the scene fills the memory. On the 3DS the overlay's images
  stay within the largest texture (1024 pixels a side); more than fits is
  `overlay.atlas-full`, above.
- **`nintendo3ds.flat-unpainted`:** reported once for each `FlatRenderer` when there is no room
  in the GPU's memory for what it paints: a list's corners or its lights' corners, the atlas's
  texture or the rectangles' indices (the list is not painted), or the pictures' texture (the
  list is painted without its pictures). Each frame tries again, a list that has not changed
  included, so it comes back once memory is freed. Make room as for `nintendo3ds.lights-unlit`:
  fewer or smaller textures and meshes, or paint the interface before the scene fills the memory.
- **`nintendo3ds.screen-not-opened`:** citro3d could not prepare the screen. Try the program in
  the Azahar emulator, and open an issue with what it prints.

## Still stuck?

Open an issue with the command you ran, the whole message, your system, and what
`go version` and `glxinfo -B` print.
