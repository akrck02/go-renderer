# 🧳 Moving to v0.5.0

This page is for someone whose program uses Go Renderer v0.4.0, the last release before this
one, and who wants it to build against v0.5.0. It covers the reorganisation of the folders, which
changed every import line. The newer Go it needs, the few other changes a program can trip on, the
names made whole words and those removed for other reasons since v0.4.0 are at the end. At the end, its imports name the
new paths, its code the new names, and `go vet` is clean.

## Why the folders changed

Up to v0.4.0, every package sat at the root, side by side. A graphics API (`opengl`), a device
(`android`), a helper of the window (`frameloop`) and a file format (`loaders`) all looked alike.
A newcomer had to open each one to learn what it was.

v0.5.0 groups them by what they are, like drawers in a cupboard:

- `backend/` holds one package per graphics API: OpenGL, OpenGL ES and WebGL2, Metal, and the
  sketches of Vulkan, WebGPU and the software renderer.
- `platform/` holds one package per device a program is built for: Android, a web page, the 3DS.
- `window/` holds the frame loop, and `window/desktop` the desktop window that runs it.
- `viewpoint/camera` holds the controllers that move a viewpoint (orbit, walk, map).
- `overlay` left `opengl`, because every backend draws it, and `loaders` became `gltf`, named for
  the one format it reads.
- `openxr` left the module for Go for Meta Quest, its only user.

The move changed no behaviour. Most packages kept their name, so only the import line changes; three
got a new name, and the code that calls them changes its qualifier.

## The new paths

All paths are under `github.com/akrck02/go-renderer/`, except the last row's.

| Old path | New path |
|---|---|
| `opengl/overlay` | `overlay` |
| `opengl/overlay/lucide` | `overlay/lucide` |
| `opengl/overlay/smallfonts` (fonts and their `cut.go`, not a package; after v0.4.0) | `overlay/smallfonts` |
| `loaders` | `gltf` |
| `frameloop` | `window` |
| `windowloop` | `window/desktop` |
| `camera` | `viewpoint/camera` |
| `gles` | `backend/gles` |
| `opengl` | `backend/opengl` |
| `metal` | `backend/metal` |
| `software` | `backend/software` |
| `vulkan` | `backend/vulkan` |
| `webgpu` | `backend/webgpu` |
| `nintendo3ds` | `platform/nintendo3ds` |
| `android` | `platform/android` |
| `android/java` (the Java sources go-ui-android's `cmd/go-ui-apk` packages) | `platform/android/java` |
| `android/callmain` | `platform/android/callmain` |
| `browser` | `platform/browser` |
| `openxr` | `github.com/akrck02/go-meta-quest/openxr`, another module |
| the root's program (`go run github.com/akrck02/go-renderer`) | `cmd/triangle` |

The helpers under `internal/` moved beside the package that uses them (`internal/etc1` into
`platform/nintendo3ds/internal`, the overlay's font helpers into `overlay/internal`). Go lets no
other module import them, so no program changes for them. The 3DS's shaders are made again with
`go generate ./platform/nintendo3ds`.

## The renamed names

Three packages took a new name, so their qualifier changes. Nothing inside them was renamed.

| Old name | New name |
|---|---|
| `loaders.LoadScene`, `loaders.ReadScene`, `loaders.InvalidGLTF`, and the rest | `gltf.LoadScene`, `gltf.ReadScene`, `gltf.InvalidGLTF`, and so on |
| `frameloop.Clock`, `frameloop.NewClock`, `frameloop.RunUpdateStep`, `frameloop.Settle`, and the rest | `window.Clock`, `window.NewClock`, `window.RunUpdateStep`, `window.SettleForCapture`, and so on |
| `windowloop.Run`, `windowloop.ForwardInput`, `windowloop.OnMainThread`, and the rest | `desktop.Run`, `desktop.ForwardInput`, `desktop.OnMainThread`, and so on |

`camera` kept its name, and its controllers are written as before (`camera.Orbit`,
`camera.NewOrbit`, `camera.Walk`). What went are its nine aliases of `viewpoint`'s names. Each was
the same type or value, so the new name is a drop-in replacement (`camera.Aspect` came after
v0.4.0):

| Old name | New name |
|---|---|
| `camera.Lens`, `camera.Rig`, `camera.Ray` | `viewpoint.Lens`, `viewpoint.Rig`, `viewpoint.Ray` |
| `camera.RayThrough`, `camera.CoveringLens`, `camera.Aspect` | `viewpoint.RayThrough`, `viewpoint.CoveringLens`, `viewpoint.Aspect` |
| `camera.DefaultFieldOfViewRadians`, `camera.DefaultNear`, `camera.DefaultFar` | `viewpoint.DefaultFieldOfViewRadians`, `viewpoint.DefaultNear`, `viewpoint.DefaultFar` |

## Error codes keep their strings

An error's code is a name programs check and people search for, so it does not move with the
folder. `gltf`'s eleven codes still read `loaders.…` (`loaders.invalid-gltf`), the desktop
window's still reads `windowloop.not-on-main-thread`, and the backends and platforms keep
`opengl.…`, `android.…` and the rest. A check with `errors.Is`, a log filter or a search for a
code works as before.

## The recipe

First require the new version: `go get github.com/akrck02/go-renderer@v0.5.0`. A program that
imported `openxr` also needs Go for Meta Quest, from its first version with that package. Then
run this from the module's root, with your work committed so `git diff` shows what it did:

```sh
# 1. The renamed packages' qualifiers, in the files that import them. A name reached through a
#    dot (node.camera.Main, each.frameloop.Elapsed()) is a field, not the package: it stays.
for rename in loaders:gltf frameloop:window windowloop:desktop; do
	old=${rename%:*} new=${rename#*:}
	grep -rl --include='*.go' "go-renderer/$old\"" . |
		xargs -r sed -i -E "s/(^|[^.[:alnum:]_])$old\.([A-Z])/\1$new.\2/g"
done

# 2. camera's aliases become viewpoint's names, and those files import viewpoint too.
aliases='Lens|Rig|RayThrough|Ray|CoveringLens|Aspect|DefaultFieldOfViewRadians|DefaultNear|DefaultFar'
grep -rlE --include='*.go' "(^|[^.[:alnum:]_])camera\.($aliases)\b" . |
	xargs -r grep -l 'go-renderer/camera"' |
	xargs -r sed -i -E "s/(^|[^.[:alnum:]_])camera\.($aliases)\b/\1viewpoint.\2/g
		s#^(\s*)(import )?\"github.com/akrck02/go-renderer/camera\"#&\n\1\2\"github.com/akrck02/go-renderer/viewpoint\"#"

# 3. The import paths. The closing quote keeps one path from matching the start of a longer one,
#    and the longer paths still come first (opengl/overlay before opengl, android/java before
#    android), so the list reads the same whichever way a line is changed.
grep -rl --include='*.go' 'akrck02/go-renderer/' . | xargs -r sed -i -E '
	s#go-renderer/opengl/overlay/lucide"#go-renderer/overlay/lucide"#
	s#go-renderer/opengl/overlay"#go-renderer/overlay"#
	s#go-renderer/loaders"#go-renderer/gltf"#
	s#go-renderer/frameloop"#go-renderer/window"#
	s#go-renderer/windowloop"#go-renderer/window/desktop"#
	s#go-renderer/camera"#go-renderer/viewpoint/camera"#
	s#go-renderer/(gles|opengl|metal|software|vulkan|webgpu)"#go-renderer/backend/\1"#
	s#go-renderer/android/(java|callmain)"#go-renderer/platform/android/\1"#
	s#go-renderer/(android|browser|nintendo3ds)"#go-renderer/platform/\1"#
	s#go-renderer/openxr"#go-meta-quest/openxr"#'

# 4. Sort the import blocks again. gofmt also drops an import a file now writes twice, as one
#    that imported both frameloop and window, or camera and viewpoint, does.
goFilesOfTheModules() { grep -rlE --include='*.go' 'akrck02/go-(renderer|meta-quest)/' .; }
goFilesOfTheModules | xargs -r gofmt -w

# 5. A file that used only camera's aliases no longer uses camera. The compiler says so a package
#    at a time, and only for the files built for the system it checks: ask it for each system the
#    program is built for (drop the ones yours is not) until it stops, dropping each import it
#    calls unused. Each system checks only the packages that build for it, as one that cannot
#    (a desktop program, for a web page) would stop the whole check. Android's packages need cgo,
#    so set NDK_CLANG to the Android NDK's clang for arm64. Then sort the import blocks again and
#    check.
vetFor() {
	env "$@" go vet $(env "$@" go list -e -f '{{if not (or .Error .DepsErrors)}}{{.ImportPath}}{{end}}' ./...)
}
vetEverySystem() {
	vetFor
	vetFor GOOS=js GOARCH=wasm
	vetFor GOOS=android GOARCH=arm64 CGO_ENABLED=1 CC="$NDK_CLANG"
	vetFor GOOS=linux GOARCH=arm GOFLAGS=-tags=nintendo3ds
}
unused='s#^(vet: )?([^:]+):([0-9]+):[0-9]+: "github.com/akrck02/go-renderer/viewpoint/camera" imported and not used#\2 \3#p'
while lines=$(vetEverySystem 2>&1 | sed -nE "$unused" | sort -u) && [ -n "$lines" ]; do
	echo "$lines" | while read -r file line; do sed -i "${line}d" "$file"; done
done
goFilesOfTheModules | xargs -r gofmt -w
go vet ./...
```

It needs GNU sed, as on Linux; on macOS, install `gnu-sed` and write `gsed`. The checks of the
other systems also print what the recipe does not read, such as C files that do not build for
them; only the unused imports matter. The 3DS's own package needs TinyGo to be checked, so a
package built for the 3DS that imports it keeps an unused camera import until
`tinygo build -target=nintendo3ds` names it. The recipe was tried on copies of Go UI, Go Engine
and a program written to hold the cases below. Each vets clean for the desktop, the web page and
Android.

What the recipe cannot know, which the compiler then names:

- A variable or parameter named like a renamed package hides the package where it lives. That is
  `window`, `desktop`, `gltf`, or `viewpoint` in a file that used camera's aliases. So
  `window.NewClock` or `gltf.ReadScene` stops compiling there: rename the variable (`glfwWindow`,
  `modelFile`, say).
- An import of `camera` under another name (`cam "github.com/akrck02/go-renderer/camera"`) keeps
  its aliases (`cam.Lens`), which no longer exist: write them as `viewpoint.Lens` and import
  `viewpoint`.

Paths outside Go files are yours to change by hand. They are scripts and CI that run
`go test ./browser` or `go run github.com/akrck02/go-renderer`. And a build of the cut fonts now runs from
`overlay/smallfonts`.

## A newer Go, and changes besides names

v0.4.0 asked for Go 1.25.6; v0.5.0 asks for Go 1.27.4. `go get` raises the `go` line of your
`go.mod` to match. An older `go` command (from Go 1.21 on) then fetches Go 1.27.4 on its own,
unless `GOTOOLCHAIN=local` tells it not to. Then it stops and names the version it needs.

These changes are not a removed name, so the table below cannot show them:

- `gles.Functions` asks for three more methods: `DeleteBuffer`, `DeleteProgram` and `Limits`. The
  module's own (`android.OpenGL`, `browser.WebGL`) have them; a program with its own implementation
  adds them, and for an OpenGL ES context `Limits` can return
  `gles.LimitsOfOpenGLES(largestSide, version, extensions)`.
- `input.State`'s clipboard and its asks of the window (`SetCursorShape`, `LockCursor`,
  `SetFullscreen`) moved into `input.Requests`, which `State` embeds. `state.Clipboard` and
  `state.SetClipboardText(text)` read as before, and so does `input.State{Clipboard: clipboard}`,
  because Go 1.27 lets a literal name a field the struct embeds. Only a file that asks for an older
  Go (`//go:build go1.25`) writes `input.State{Requests: input.Requests{Clipboard: clipboard}}`.
- `viewpoint.Lens` gained a `Focus` field, so a `Lens` written without field names
  (`viewpoint.Lens{position, target, …}`) no longer compiles: name the fields.
- `window.Clock` (was `frameloop.Clock`) and `overlay.Measurer` now hold a function and a slice,
  so two of them no longer compare with `==` and cannot be a map key. `NewClock` and
  `NewMeasurer` give pointers: compare those, which tells one clock or measurer from another.
- `frameloop.Settle` is now `window.SettleForCapture(app, drawFrame)`: it draws the few frames
  before a capture as well as those while the program moves, and reads the application's feed
  itself. Given `Feed.TakeFrameRequest`, the old one judged a frame's time left, not the delay
  asked, and kept drawing.
- The backends not built yet (`software`, `vulkan`, `webgpu`, and Metal's immediate-mode
  `metal.Window` and `metal.Renderer`) name one `window.Unbuilt` value instead of two empty types
  each. `&software.Window{}` becomes `software.Window`, and `software.Renderer{}` becomes
  `software.Renderer`; the same for the other three. All four now share one type. So a type
  switch or assertion on `*software.Window` no longer compiles, and cannot tell them apart. Compare
  the value (`backend == software.Window`), or the error its methods return (`errors.Is(err,
  software.NotImplemented)`).
- A window loop runs a frame with one call, `clock.Frame(app, window.Surface{Resized: resized},
  paint)`, which gives back whether a step ran and whether the frame was painted. It replaces the
  three calls `window` gave a loop, made in order: `StepFrame(clock, app, resized)`, then
  `PaintWanted(app, fresh, behind, stepped)`, then `NoteFrameRequest(clock, app)` after painting.
  All three are gone. `Surface`'s `Fresh` and `Behind` stand for `PaintWanted`'s
  two flags, and `Exposed` for a repaint the system asked for. The desktop's `opengl.Window.Draw`
  no longer skips a frame that `Application.Unchanged` says repeats, because the loop already
  checks before it draws. A program that calls `Draw` itself checks `Unchanged` first.
- `overlay.Painter` paints a draw list with `PaintList(list, width, height, scale)`, and a scene
  with `PaintScene` as before. `Paint(overlay, anchors, frame)` is gone. A call that wrapped a list
  in an overlay, `painter.Paint(&scene.Overlay{Drawing: list}, nil, overlay.Frame{Width: width,
  Height: height, Scale: scale})`, becomes `painter.PaintList(list, width, height, scale)`.
  `Frame`, which only `Paint` took, is gone with it. So are `Project` and `Projection`, which
  placed a world point on screen for the labels and had no caller outside the overlay.
- `overlay.Painter`'s `Warn` and `Report` take an error, not a string, so a program tells the
  problems apart by their codes: `failure.Is(problem, overlay.AtlasFull)`, `gles.MeshSplit`, and
  the rest on the troubleshooting page. `painter.Warn = func(message string) {…}` becomes
  `func(problem error) {…}`, and `problem.Error()` is the text it had before.

## Water moved out of the core

The core no longer knows what a sea is. The sea, its tides, rivers and waterfalls are now the
`water` package's, which sits beside the core. It is built on pieces any surface can use: a
material's own shading (`scene.Shading`), the ground's depth below a surface, and nodes that
follow the camera. Reading them from a glTF file is `water/waterfile`'s. The recipe does not
touch these names, and the compiler names each one a program still uses.

| Gone from `scene` and `internal/sceneplan` | What replaces it |
|---|---|
| `Water` | `water.SeaSettings`, given to `water.NewSea`, and the sea added with `sea.AddTo(world)` |
| `Environment.Water` | the sea's two nodes in the scene; `water.SeaIn(world)` finds the sea again |
| `Water.Variation`, `LevelVariation` | `SeaSettings.Tide`, a `*water.Tide` with the same grids and area |
| `Water.Variation.Angle` (written) | `sea.SetTideAngle(radians)`, which changes one shading parameter |
| `Water.Variation.Angle` (read) | `sea.TideAngle()` |
| `Water.Variation.Dirty` and its `TakeChanges` | none: the tide's grids are uploaded once; make a new sea for new grids |
| `Water.LevelAt(x, z)` | `sea.LevelAt(x, z)` |
| `Water.Effective()` | the zeros of `water.SeaSettings` take the same defaults; `sea.WaveLength()` gives the wave length |
| `LevelVariation.OffsetAt(x, z)` | `tide.OffsetAt(x, z, angle)` |
| `WaterKind` | a material with `Shading: water.River(sea.WaveLength())` and `Transparent: true` |
| `WaterfallKind` | a material with `Shading: water.Waterfall()` and `Transparent: true` |
| `GlowKind`'s number | 2 instead of 4: a program that stored kinds as numbers writes them again; glTF files name kinds and do not change |
| a glTF file's `water` extras and `water`/`waterfall` kinds, read by `gltf.LoadScene` alone | `gltf.LoadScene(path, waterfile.NewReader())` |
| the viewer stopping the walker at the sea | `options.Blocked = sea.Blocks(world)` |
| `Planner.WaterGridDivisions` (of `internal/sceneplan`) | `water.SeaSettings.GridDivisions` (or `sample.Settings.SeaGridDivisions` for the sample island) |

A few names beside the core changed with it, for any program or script that reads them:

| Before | Now |
|---|---|
| `PassTimes.Seabed` (`opengl.PassTimes`, `metal.PassTimes`) | `PassTimes.GroundDepth`, the ground depth map's pass |
| the profiler's pass named `"seabed"` | `"ground depth"` |
| the benchmark's line `GPU seabed` (`visor -benchmark`) | `GPU depth    … (the ground depth map)` |
| a file's tide that cannot be read: `loaders.invalid-gltf` (`gltf.InvalidGLTF`) | `waterfile.invalid-tide` (`waterfile.InvalidTide`), from the water reader |
| none: GLES shaders had no time | `gles.SceneRenderer.Seconds`, the time shadings read; set it before each `Draw`, or a shading that moves with time stands still (the water package's GLES sea reads none: it has no waves) |

A program that made its sea in the environment and turned its tide:

```
// before
world.Environment.Water = &scene.Water{Level: 0, Size: 2000, Variation: tide}
...
world.Environment.Water.Variation.Angle = angle
level := world.Environment.Water.LevelAt(x, z)
```

makes the sea as a thing of its own, keeps it, and asks it:

```go
// after
sea := water.NewSea(water.SeaSettings{Level: 0, Size: 2000, Tide: tide}) // tide is a *water.Tide
sea.AddTo(world)
options.Blocked = sea.Blocks(world) // the walker stays out of the sea, as it did
...
sea.SetTideAngle(angle)
level := sea.LevelAt(x, z)
```

A river's material that named its kind takes the river's shading instead:

```
// before
river := &scene.Material{Kind: scene.WaterKind, BaseColor: blue, Transparent: true}
// after
river := &scene.Material{Shading: water.River(sea.WaveLength()), BaseColor: blue, Transparent: true}
```

## Names made whole words

Five names were shortened words, against the rule that a name is whole words. Each kept its type
and what it does, so the new name is a drop-in replacement:

| Package | Old name | New name |
|---|---|---|
| `draw2d` | `Image.ID()` | `Image.Number()` |
| `platform/android` | `GL` | `OpenGL` |
| `platform/android` | `Headset.Config` | `Headset.Configuration` |
| `platform/android` | `Channel.ID` | `Channel.Identifier` |
| `platform/android` | `AccessibleNode.ID` | `AccessibleNode.Identifier` |

## Names gone since v0.4.0 for other reasons

Between v0.4.0 and the reorganisation, a few exported names went away while their packages were
reworked. The recipe does not touch them, and the compiler names each one a program still uses. `git
log -S'NewAtlas' v0.4.0..v0.5.0` lists the commits that changed a name's count, newest first: the
first one removed it, and its message and diff say what took its place. Each is given by the
package's new path:

| Package | Names gone |
|---|---|
| `window` (was `frameloop`) | `Clock.Advance`, `Clock.BorrowStep`, `Clock.StepOnce`, `Clock.Steps`, `Clock.UntilNextStep` |
| `window/desktop` (was `windowloop`) | `ApplyCursorLock` |
| `viewpoint/camera` | `Controller` |
| `overlay` | `Entry`, `NewAtlas`, `NewPictures` |
| `platform/android` | `YUVPlanes` |
| `platform/browser` | `Canvas.Attach` |
| `platform/nintendo3ds` | `EyeCamera`, `Orthographic` |

The change marks of `scene` went from three ways of reading to one. A program that sets `Dirty`
or calls `MarkChanged` changes nothing; one that reads the marks, as a renderer does, moves so:

| Gone from `scene` | What replaces it |
|---|---|
| `Mesh.ClearDirty()` then `Mesh.Version()` | `Mesh.TakeChanges()`, which returns the version |
| `Mesh.Version()` (with `Dirty` checked beside it) | `Mesh.TakeChanges()` |
| `LevelVariation.ClearDirty()`, `LevelVariation.Version()` | gone with the core's water: see [water moved out of the core](#water-moved-out-of-the-core) |
| `Instances.Version()` | `Instances.TakeChanges()` |
| `Instances.Changed` (the field) | `Instances.MarkChanged(indices...)` to write it; readers use `TakeChanges` and `ChangedSince` |

The defaults of a field left zero are read one way too: through the whole value, filled in.

| Gone from `scene` | What replaces it |
|---|---|
| `Environment.EffectiveLight()` | `Environment.Effective()` |
| `Environment.EffectiveSky()` | `Environment.Effective().Sky` |
| `Environment.EffectiveVerticalScale()` | `Environment.Effective().VerticalScale` |
| `Water.EffectiveWaveLength()` | `water.Sea.WaveLength()` (see [water moved out of the core](#water-moved-out-of-the-core)) |
| `Water.EffectiveFloorDepth()`, `Water.EffectiveColorDepth()`, `Water.EffectiveShoreFade()` | the same fields of `water.SeaSettings`, whose zeros take the same defaults |
