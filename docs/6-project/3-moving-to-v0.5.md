# 🧳 Moving to v0.5.0

This page is for someone whose program uses Go Renderer and who wants it to build against v0.5.0.
At the end, its imports name the new paths, its code the new names, and `go vet` is clean.

## Why the folders changed

Up to v0.4.0, every package sat at the root, side by side: a graphics API (`opengl`), a device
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

No behaviour changed. Most packages kept their name, so only the import line changes; three got a
new name, and the code that calls them changes its qualifier.

## The new paths

All paths are under `github.com/akrck02/go-renderer/`, except the last row's.

| Old path | New path |
|---|---|
| `opengl/overlay` | `overlay` |
| `opengl/overlay/lucide` | `overlay/lucide` |
| `opengl/overlay/smallfonts` (fonts and their `cut.go`, not a package) | `overlay/smallfonts` |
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
| `frameloop.Clock`, `frameloop.NewClock`, `frameloop.StepFrame`, `frameloop.Settle`, and the rest | `window.Clock`, `window.NewClock`, `window.StepFrame`, `window.Settle`, and so on |
| `windowloop.Run`, `windowloop.StartGLFW`, `windowloop.CursorLock`, and the rest | `desktop.Run`, `desktop.StartGLFW`, `desktop.CursorLock`, and so on |

`camera` kept its name, and its controllers are written as before (`camera.Orbit`,
`camera.NewOrbit`, `camera.Walk`). What went are its nine aliases of `viewpoint`'s names. Each was
the same type or value, so the new name is a drop-in replacement:

| Old name | New name |
|---|---|
| `camera.Lens`, `camera.Rig`, `camera.Ray` | `viewpoint.Lens`, `viewpoint.Rig`, `viewpoint.Ray` |
| `camera.RayThrough`, `camera.CoveringLens`, `camera.Aspect` | `viewpoint.RayThrough`, `viewpoint.CoveringLens`, `viewpoint.Aspect` |
| `camera.DefaultFieldOfViewRadians`, `camera.DefaultNear`, `camera.DefaultFar` | `viewpoint.DefaultFieldOfViewRadians`, `viewpoint.DefaultNear`, `viewpoint.DefaultFar` |

## Error codes keep their strings

An error's code is a name programs check and people search for, so it does not move with the
folder. `gltf`'s twelve codes still read `loaders.…` (`loaders.invalid-gltf`), the desktop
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

# 4. A file that used only camera's aliases no longer uses camera. The compiler says so a package
#    at a time, so ask again until it stops, dropping each import it calls unused; then sort the
#    import blocks again and check.
unused='s#^(vet: )?([^:]+):([0-9]+):[0-9]+: "github.com/akrck02/go-renderer/viewpoint/camera" imported and not used#\2 \3#p'
while lines=$(go vet ./... 2>&1 | sed -nE "$unused" | sort -u) && [ -n "$lines" ]; do
	echo "$lines" | while read -r file line; do sed -i "${line}d" "$file"; done
done
grep -rlE --include='*.go' 'akrck02/go-(renderer|meta-quest)/' . | xargs -r gofmt -w
go vet ./...
```

It needs GNU sed, as on Linux; on macOS, install `gnu-sed` and write `gsed`. It was tried on
copies of Go UI, Go UI for Android, Go Engine and Go for Meta Quest: each vets clean, and the
files built for a web page, Android and the 3DS find every package they import.

Two things the recipe cannot know, which the compiler then names:

- A file that imported both `frameloop` and `window` now imports `window` twice ("window
  redeclared in this block"): delete one of the two lines.
- A variable named `window` hides the package where it lives, so `window.NewClock` stops
  compiling there: rename the variable (`glfwWindow`, say).

Paths outside Go files are yours to change by hand: scripts and CI that run `go test ./browser`
or `go run github.com/akrck02/go-renderer`, and a build of the cut fonts, which now runs from
`overlay/smallfonts`.
