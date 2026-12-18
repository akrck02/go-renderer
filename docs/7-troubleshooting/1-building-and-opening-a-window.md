# 🧰 Building and opening a window

This chapter is for anyone whose build, window or program does not work. Find the message you see,
and read the fix under it. Every error of the library starts with its code (`opengl.…`,
`loaders.…`), so searching these pages for the code finds it. This page covers the build and the
window; the others cover [messages while it runs](2-messages-while-it-runs.md), [files a program
reads](3-files-a-program-reads.md), and [graphics drivers and other
platforms](4-drivers-and-other-platforms.md).

## Building

### `fatal error: GL/gl.h`, `X11/Xlib.h` or `wayland-client.h`: No such file or directory

The window goes through GLFW, which cgo compiles from C. C needs the headers of OpenGL, X11 and
Wayland, and Go needs a C compiler. On Debian or Ubuntu:

```sh
sudo apt install gcc libgl1-mesa-dev xorg-dev libwayland-dev libxkbcommon-dev
```

Fedora's packages are in [get started](../2-get-started.md). The first build compiles GLFW, so it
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
  [Metal](../4-guides/7-metal.md).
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

On a dense screen the window keeps its size either way. On X11 a window is measured in pixels.
So it opens as many times larger as the screen's scale (`Xft.dpi`, which GNOME sets when
XWayland scales natively). Its size and the cursor reach the program in layout pixels, as they
do on Wayland and macOS.

### `windowloop.not-on-main-thread: the window loop must run on the main thread; call runtime.LockOSThread …`

Only macOS gives a window its events on the program's first thread alone. So only macOS checks
it, and only there does this code appear. Linux and Windows give a window its events on
whichever thread opened it. Lock the first thread in package `main` anyway, so the program also
runs on a Mac:

```go
func init() { runtime.LockOSThread() }
```
