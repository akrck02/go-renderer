# 🔭 The viewer

`cmd/visor` opens a glTF 2.0 scene (`.glb` or `.gltf`) and lets you explore it. Fly around it like
a bird, walk on the ground at eye height, or look at it as a flat map. Move the sun to see it at
dawn or at night. Take a picture, or measure how fast it draws.

```bash
go run ./cmd/visor scene.glb
go run ./cmd/visor -walk scene.glb
go run ./cmd/visor -map scene.glb                 # a 2D map seen from straight above
go run ./cmd/visor -isometric scene.glb           # the same map, at the classic isometric angle
go run ./cmd/visor -capture frame.png scene.glb   # one frame to PNG, hidden window
go run ./cmd/visor -sample island                 # a built-in made-up island, no file needed
go run ./cmd/visor -benchmark 120 scene.glb       # CPU and GPU times per pass, draw calls, triangles
```

Flags go before the scene: Go reads them only up to the first argument that is not one. So
`visor scene.glb -walk` is refused (`visor.extra-arguments`), as are two scenes, or a file beside
`-sample`. Only `-h` after the scene still lists the options. A scene whose name starts with `-`
goes after `--`, which ends the flags: `visor -walk -- -scene.glb`. Go reads `-scene.glb` as a
flag it does not know. So when a refused flag names a file that is there, the visor says so. It
shows the `--` way to open it.

<table>
<tr><th width="50%">Orbit (the default)</th><th width="50%">Walking (<code>-walk</code>, or <code>Tab</code>)</th></tr>
<tr>
<td><img alt="The sample island from the orbit camera: the forest, the summit, the river and the village with its label" src="../images/orbit.png"></td>
<td>
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../images/walk-dark.png">
  <img alt="At eye height in the village square, facing the harbour house, by day (light theme) or at night (dark theme)" src="../images/walk-light.png">
</picture>
</td>
</tr>
<tr>
<td><code>go run ./cmd/visor -sample island</code></td>
<td><code>-sample island -walk -look-at 20,32 -heading 0 -pitch 14</code>, and <code>-sample night</code> for the night</td>
</tr>
</table>

The viewer **draws only when something changes**: a key or button held, the mouse moving the
camera, a camera easing to a stop. The sun turning, a notice fading and the window resized count
too. In between it sleeps and uses no processor or GPU, and the water and clouds stand still until the next
frame. `-continuous` draws every frame instead; a program that passes an update function (a
simulation) and `-benchmark` always do.

A material's own shading may not build on this computer (a source the driver refuses). Then the
material is drawn with the core's plain shading, a mesh's or any of its detail levels'. The viewer says so
once while the scene holds that shading, in a notice that names it and gives the driver's reason.
It looks for them every 60 frames drawn, starting with the first.

### Editing the scene

`viewer.Edit` shows a scene like `viewer.Run`, for a program that changes it in answer to the user
(a level editor, a floor plan designer). Its function runs at every step, before the viewer's own
controls. It receives a `viewer.View`: the camera that drew the frame the user is looking at and
the window's size. `View.PointOnPlane(x, y, height)` and `View.PointOnGround(x, y)` turn a point of
the window into a point of the scene. The point of the window is the pointer, `input.State.CursorX`
and `CursorY`. The point of the scene is on a flat floor, or on the walkable ground with its
relief. The viewer keeps drawing on demand. A program that claims the mouse
(`input.State.ClaimMouse`, as Go UI does over its panels) keeps it from the camera for that step.
`viewpoint.RayThrough` is the ray behind both, for any camera. A drag that turns the camera also
ends with a release. So act on `input.State.Clicked`, not on `ButtonReleased`. `Clicked` is true
only when the button came up near where it went down. In a click's step, `CursorX` and `CursorY`
are where it was clicked, even when the hand went on within that step. The move is the next
step's:

```go
viewer.Edit(world, options, "Editor", func(world *scene.Scene, state *input.State, step float64, view viewer.View) {
	if point, onGround := view.PointOnGround(state.CursorX, state.CursorY); onGround && state.Clicked(input.MouseLeft) {
		placeSomething(world, point)
	}
})
```

An editor also moves the view for the user, as when they open another part of what they edit or
press a zoom button. `View.FrameGround(minimumX, minimumZ, maximumX, maximumZ)` aims the cameras at
a rectangle of ground and fits the map's span to it. `View.ZoomBy(2)` shows half as much, and
`View.Span()` says how much ground the map shows, for a zoom label. Both move the orbit and the
map, never the walker: someone walking stays where they stand. Framing and zooming act after
the step, so the frame the user sees and the point under the pointer still agree. A rectangle of no
ground leaves the cameras where they were. The bounds of an empty selection run from +∞ to −∞, a
minimum past its maximum, a corner that is not a number: each is such a rectangle. Framing nothing
should not throw the view into the middle of the world.

## Orbit camera (default)

| Control | Action |
|---|---|
| Left drag | Rotate around the target |
| Right drag (or shift + left drag) | Pan |
| Scroll | Zoom |
| `←` `→` | Rotate |
| `↑` `↓` | Tilt |
| `+` `-` | Zoom in or out |

## Walking (`Tab` switches)

The walk starts where the orbit looks, facing the same way; `Tab` back (or `M` for the map) looks
at where the walker stands, the way it faced.

| Control | Action |
|---|---|
| `W` `A` `S` `D` | Move forward, left, back, right |
| `↑` `↓` | Move forward or back |
| `←` `→` | Turn |
| Drag with the left or right button | Look around |
| `Shift` | Run |
| `[` `]` | Walk slower or faster (×1.5 per press) |

The walker stays on the ground: it stops where there is none, and the visor stops it at the sea's
edge too (`water.Sea.Blocks`). A program that runs the viewer can say where else it cannot go, a
wall or a fence, with `Options.Blocked`. A blocked place keeps the walker out but never in: one
that the rising tide reaches can still walk back to the sand.

```go
options.Blocked = func(x, z float32) bool { return x > 100 } // a fence along x = 100
```

## Map (`M` switches)

`M` goes round three views: the orbit camera, a map seen from straight above, and an isometric
view, then back to the orbit. Both maps use an orthographic camera: nothing gets smaller with
distance, so lengths and areas can be compared anywhere on screen, as on a printed map. Fog is
lifted while a map is shown.

<table>
<tr><th width="50%">From straight above (<code>-map</code>)</th><th width="50%">Isometric (<code>-isometric</code>)</th></tr>
<tr>
<td><img alt="The island from straight above, north up, without perspective" src="../images/map.png"></td>
<td><img alt="The island at the classic isometric angle, without perspective" src="../images/isometric.png"></td>
</tr>
</table>

| Control | Action |
|---|---|
| Drag with the left or right button | Move the map (the ground follows the cursor) |
| `←` `→` `↑` `↓` | Move the map |
| Scroll, `+` `-` | Zoom |
| `Q` `E` | Turn a quarter (north is up until you turn it; the map keeps its turn when you leave and come back) |
| `Tab` | Leave the map and walk, facing the way the map's top faced |

## Sun, sky and scene (all modes)

| Key | Action |
|---|---|
| `J` `L` | Turn the sun |
| `I` `K` | Raise or lower the sun (below the horizon it is night) |
| `N` | Jump between day and night |
| `Z` `X` | Less or more vertical exaggeration, from 1 to 8 (not while walking); a scale the program set outside that range stays until a key moves it back in |
| `F` | Fog (toggle) |
| `O` | Shadows (toggle) |

<table>
<tr><th width="50%">Low sun (<code>-sun-elevation 4 -sun-azimuth 270</code>)</th><th width="50%">Night (<code>-night</code>, or <code>-sample night</code>)</th></tr>
<tr>
<td><img alt="The island at dusk: long shadows across the forest and a pale sky at the horizon" src="../images/dusk.png"></td>
<td><img alt="The island at night, lit by the moon, the label still readable" src="../images/night.png"></td>
</tr>
</table>

## Options

| Option | Effect |
|---|---|
| `-walk` | Start walking on the ground |
| `-map` | Start with the map seen from above (`-zoom` and `-look-at` work too) |
| `-isometric` | Start with the isometric map |
| `-night` | Start at night |
| `-sun-elevation D` | Place the sun this many degrees above the horizon (negative is below it: night) |
| `-sun-azimuth D` | Place the sun this many degrees clockwise from north |
| `-zoom F` | Initial orbit distance as a fraction of the default (0.1 = ten times closer; 0 or less keeps the default) |
| `-look-at x,z` | Start centred on this point, in scene units; with `-walk`, start walking there |
| `-heading D` | With `-walk`, start facing this way: degrees clockwise from north (−z) |
| `-pitch D` | With `-walk`, start looking up this many degrees (negative = down), at most about 74 |
| `-eye-height H` | With `-walk`, eye height in scene units (0 = a share of the scene size) |
| `-walk-speed S` | Walking speed in scene units per second (0 = a share of the scene size); `[` `]` then change it within a range around it, so a small scene in large units (a plant in kilometres) walks at a person's pace |
| `-no-shadows` | Start without sun shadows |
| `-width W` | Window width, in pixels, from 1 to 16,384 (what OpenGL 4.1 promises a framebuffer can be) |
| `-height H` | Window height, in pixels, from 1 to 16,384 |
| `-capture frame.png` | Render one frame to a PNG with a hidden window, and exit (the [overlay](3-overlay.md) included) |
| `-benchmark N` | Measure N frames (N above 0), print CPU and GPU times per pass, draw calls and triangles, and exit |
| `-no-vsync` | Do not wait for the display; the window title shows the real frames per second |
| `-cpu-profile file` | Write a CPU profile of the session for `go tool pprof`; Ctrl-C ends the session with 130, SIGTERM with 143, and both still write it |
| `-continuous` | Draw every frame, so the water, clouds and plants in the wind keep moving while nothing else happens |
| `-backend B` | What draws: `automatic` (Metal on macOS, OpenGL elsewhere), `metal` or `opengl` |
| `-sample S` | Open a built-in scene instead of a file: `island` (package `scene/sample`) or `night`, the island at night |
| `-time S` | Draw every frame as if S seconds had passed: water and clouds stand still, so captures can be compared |

`go run ./cmd/visor -h` (or `-h` after the scene) lists the options and exits with 0.

The visor exits with 2 when the scene could not be opened. That happens with:

- an unknown option, or a width, height or benchmark of 0 or less
- a width or height above 16,384
- a `-look-at` that is not `x,z`
- a number flag that is not finite (`NaN`, `Inf`)
- an unknown `-backend`, no file or sample named, or an unknown sample
- anything after the scene, or a file that fails to load
- a `-capture` path that is the scene file itself, which the PNG would overwrite
- a `-cpu-profile` path that is the scene file or the `-capture` path, which it would overwrite

It exits with 1 when the session itself, or its CPU profile, fails. Each failure is printed with
its code, to search for. Only a missing scene prints just the usage. The codes are
`visor.invalid-flag`, `visor.unknown-sample`, `visor.extra-arguments`,
`visor.capture-is-the-scene`, `visor.profile-is-the-scene`, `visor.profile-is-the-capture`,
`visor.scene-not-loaded`, `visor.profile-not-started`, `viewer.not-positive`,
`viewer.not-a-whole-number`, `viewer.too-large`, `viewer.invalid-point`, `viewer.not-finite`,
`viewer.unknown-backend` and `loaders.…`. A refused flag names its own code
after the visor's (`visor.invalid-flag: invalid value "0" for flag -width: viewer.not-positive:
"0"`). Go's flag package keeps only an error's words. So a program that registers the viewer's
flags gets that code as text, not as an error it can check.

Other programs reuse these options: `viewer.Options.RegisterFlags` adds them to any flag set, as
Go Simulator's live simulator does.

In Go, `viewer.Options` keeps the window's size and the backend at the top and the rest in three
groups, so a program finds a setting by what it is for:

```go
options := viewer.DefaultOptions()
options.Start.Walking = true                 // Start: where the view begins (-walk, -map, -look-at, the sun)
options.Rendering.NoShadows = true           // Rendering: how frames are drawn (-no-shadows, -continuous, -time)
options.Measure.CapturePath = "frame.png"    // Measure: a capture or a benchmark instead of exploring
err := viewer.Run(world, options, "Island", nil)
```

A benchmark writes its report to `options.Measure.Output` (the standard output by default), with
the scene's loading time when the program sets `Measure.LoadingTime`.

<table>
<tr><th width="50%">With shadows (the default)</th><th width="50%">Without (<code>-no-shadows</code>, or <code>O</code>)</th></tr>
<tr>
<td><img alt="The village with the trees and the house casting shadows" src="../images/shadows-on.png"></td>
<td><img alt="The same view without shadows: flatter, the trees float on the ground" src="../images/shadows-off.png"></td>
</tr>
<tr><td colspan="2" align="center"><code>go run ./cmd/visor -sample island -zoom 0.35 -look-at 20,15 -capture frame.png</code></td></tr>
</table>

---

[← All the documentation](../1-overview.md)
