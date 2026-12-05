# 🧰 Troubleshooting

This page is for anyone whose build or window does not work. Find the message you see, and read
the fix under it.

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

Packages that need no window (`scene`, `draw2d`, `input`, `loaders`, `gles`, `opengl/overlay`)
build without cgo. Only `opengl`, `windowloop`, `viewer`, `metal` (on macOS), `cmd/visor` and the
root's `main.go` need it.

### Warnings on macOS: `'glClear' is deprecated`, `MTLStorageModeManaged is deprecated`

They are warnings, not errors: the program still builds and runs.

- **OpenGL** has been deprecated on macOS since 2018. Every OpenGL call warns when GLFW and
  go-gl compile. On a Mac, the viewer draws through Metal by default; see
  [Metal](4-guides/7-metal.md).
- **Metal**: newer SDKs (macOS 27) mark `MTLStorageModeManaged` as deprecated. Only reading a
  frame back uses it (`metal/readback_darwin.h`), and only on Intel Macs, which need it; Apple
  silicon uses shared memory. The file silences the warning, so you should not see it; if you do,
  the build is still fine.

## Opening a window

### `VersionUnavailable` or `GLX: Failed to create context`

The renderer asks for **OpenGL 4.1, core profile**. The graphics driver offers less. Check what it
offers:

```sh
glxinfo -B | grep "core profile version"
```

Update the driver, or use Mesa's software one (`LIBGL_ALWAYS_SOFTWARE=1`), which gives 4.5 on
any computer, slowly. In a virtual machine, turn on 3D acceleration.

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

Windows only receive their events on the program's first thread (macOS insists). Lock it in
package `main`:

```go
func init() { runtime.LockOSThread() }
```

## Messages while it runs

### `visor.unknown-sample: "desert"`

`-sample` names a scene built into the visor, and there are two: `island` and `night`. The visor
exits with code 2. Pick one of them, or give a file instead: `go run ./cmd/visor island.glb`.

### `invalid value "0" for flag -width: viewer.not-positive: "0"`

`-width`, `-height` and `-benchmark` count pixels or frames, so they take a whole number above
zero. The visor prints its usage and exits with code 2. Give a positive number, or leave the flag
out for its default. Its cousins are `viewer.invalid-point` (`-look-at` wants two numbers,
`x,z`) and `viewer.unknown-backend` (`-backend` takes `opengl`, `metal` or `automatic`).

### `visor.profile-not-started: …/cpu.out: open …: no such file or directory`

`-cpu-profile` writes a profile of the processor to the file it names, and the file could not be
created: its folder does not exist, or you may not write there. The visor exits with code 1. Make
the folder first, or name a file in one you can write to.

### `loaders.declares-too-much: the file declares more than the loader makes for its size`

The file asks for more memory than its size makes sense of: what the loader builds from it may
take 64 bytes for each byte of the file and its buffers, and at least 256 MiB. A real model never
grows that much; a broken export or a hostile file (a kilobyte declaring millions of instances of
zeros) does. Export the file again; if it is real and still refused, open an issue with it.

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
allows. Some text or pictures are not drawn. Use fewer or smaller pictures, or fewer text sizes.

Why each one happens, and what it costs, is in [when the device is
small](4-guides/15-when-the-device-is-small.md).

## Other platforms

### In a browser: `build constraints exclude all Go files in …/opengl`

`opengl`, `windowloop` and `viewer` need GLFW, which does not exist in a browser. A web page uses
`browser` and `gles` instead; see [in a web browser](4-guides/5-web.md). The CI vets every package a
page can use with `GOOS=js GOARCH=wasm`.

### Android: `ld: cannot find -llog`, or the app closes at once

An Android program is a shared library built with the NDK's compiler for each architecture, with
`CGO_ENABLED=1 GOOS=android` and `-buildmode=c-shared`. The whole command, and the 16 KB alignment
recent phones need, are in [on Android](4-guides/6-android.md#building).

### The Nintendo 3DS: `unknown target nintendo3ds`

The 3DS build needs a TinyGo with the `nintendo3ds` target (a separate fork, not upstream TinyGo)
and devkitPro's libctru and citro3d. See [on the Nintendo 3DS](4-guides/8-3ds.md#building).

## Still stuck?

Open an issue with the command you ran, the whole message, your system, and what
`go version` and `glxinfo -B` print.
