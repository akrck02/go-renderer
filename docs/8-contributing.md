# 🤝 Contributing

This page is for someone who wants to change Go Renderer. At the end you will know where each
part lives, how to build and test it, and how a change is proposed.

## The layout of the code

Each folder is one idea, and dependencies point one way: the scene knows nothing of OpenGL.

| Folder | What lives there | Needs |
|---|---|---|
| `graphics`, `immediate`, `window` | Vectors and matrices, the immediate-mode `Renderer` contract, a program's window and loop | plain Go |
| `scene`, `scene/sample`, `gltf` | The retained scene, glTF files, the sample island | plain Go |
| `water`, `water/waterfile` | The sea, rivers and waterfalls, and reading them from glTF files | plain Go |
| `internal/shading` | What every backend's shaders agree on; the sources live in each backend | plain Go |
| `internal/sceneplan` | What a frame draws, decided once for every backend; internal, as only the module's backends use it | plain Go |
| `internal/grapheme` | What Unicode says of where a text may be cut (accents, conjuncts, Hangul, flags), and its compositions of a letter and an accent, for the overlay and dead keys | plain Go |
| `overlay/internal/circlemask` | The overlay's circles drawn as masks: a disc, a ring, a soft shadow | plain Go |
| `internal/collectortest` | Waiting in tests for the collector to free what they let go of, up to a generous deadline | plain Go |
| `platform/android/internal/deadkeys` | What a keyboard's dead keys type: the accent kept for the next letter, and Unicode's compositions (´ then e is é), for Android's keys | plain Go |
| `platform/nintendo3ds/internal/etc1` | Pixels encoded in ETC1, Khronos' compressed texture format, a 4 × 4 block at a time, for the 3DS's textures | plain Go |
| `platform/android/internal/keyreading`, `platform/android/internal/pointerreading`, `platform/android/internal/framepacing` | Android's key and pointer events read as input (a key by what the layout writes on it, Back, shortcuts, dead keys' accents, touches, pinches and the mouse), and when its loop paints and how long it waits; the `android` package reads the events in cgo and hands each over | plain Go |
| `platform/android/internal/crashreport`, `platform/android/internal/emojipicture`, `platform/android/internal/orientation`, `platform/android/internal/videoframe` | What the `android` package gets from the system, read in plain Go: the last crash's report, an emoji picture from Java, the rotation sensor's reading as the screen's orientation, a film's decoded frame as RGBA | plain Go |
| `internal/handles`, `internal/fitting` | What each renderer made on the GPU for a scene's thing (a mesh's buffers, a sky image's texture), kept once for each renderer that draws it; and fitting an upload to a device, a picture shrunk to its largest texture and a mesh split where its indices run out | plain Go |
| `overlay/internal/fontfiles`, `overlay/internal/colourfont`, `overlay/internal/colourfont/colourfonttest` | Reading font files, colour (emoji) fonts, and the small colour font their tests draw with | plain Go |
| `input`, `viewpoint`, `viewpoint/camera`, `draw2d`, `svg` | Input (what programs read, and the `Feed` backends write), where a scene is seen from (the `Lens`), the camera controllers that move it, 2D draw lists, SVG pictures | plain Go |
| `backend/opengl`, `window/desktop` | The desktop backend: GLFW and OpenGL 4.1 | cgo |
| `overlay` (with its icon font in `overlay/lucide`) | The overlay every backend draws its 2D lists with: text, icons, pictures | plain Go |
| `backend/metal` | The Metal backend on macOS (Objective-C) | cgo, macOS |
| `backend/gles` | The OpenGL ES renderers, shared by the web page, Android and headsets | plain Go |
| `platform/android/java` | The Java an Android program carries as source, for what Android only offers to Java | the Android SDK |
| `platform/browser`, `platform/android` (with `platform/android/callmain`) | The web page, the Android activity (a headset's too) | WebAssembly or the NDK |
| `platform/nintendo3ds` | The Nintendo 3DS, through citro3d | TinyGo |
| `backend/software`, `backend/vulkan`, `backend/webgpu` | Backends of the immediate-mode contract, to be built later: every function returns `<backend>.not-implemented` | — |
| `failure` | Error codes shared by every package | — |
| `viewer`, `cmd/…` | The viewer and the programs | cgo |
| `docs/` | These pages; `docs/5-reference` is generated | — |
| `rules/` | The guards that check the whole module (its floors, layout, error codes, comments, docs and CI): tests only, run from the module's root | plain Go |

The bigger picture is in [the architecture](4-guides/1-architecture.md).

### Where new code goes

New code goes in the package of the idea it belongs to, beside the code it works with. A new idea
gets a package named for it (`viewpoint`, `fitting`), never a `util` or a `common`; one only the
module's own packages use goes under `internal/`. The guards in `rules/` check these rules, so a
change that breaks one fails before anyone reads it. `rules/` holds tests only, in package `rules`,
and reads the whole module from its root:

| Rule | Checked by |
|---|---|
| Imports point down the floors; every backend sits in `backend/`; no backend or platform imports another; the scene and what fills it import nothing that draws; `internal/` packages import nothing above them | `rules/architecture_test.go` |
| Only the OpenGL backend and the programs that pick a backend (the viewer, the commands) import a package under `backend/opengl/` | `rules/opengl_imports_test.go` |
| A test lives in the package whose behaviour it tests, beside its code | `rules/tests_beside_code_test.go` |
| A test file is named after the source file it tests | `rules/test_files_test.go` |
| A function, a test's included, fits in about 40 lines | `rules/function_length_test.go`, `rules/test_function_length_test.go` |
| A package comment's map of its files names each file, by its whole name, and no other | `rules/file_maps_test.go` |
| Every public name has a comment, and it starts with the name | `rules/doc_comments_name_test.go` |
| A `package.Name` a guide writes, in backticks or in a block of Go, is declared by that package | `rules/docs_package_names_test.go` |
| A name a comment gives is declared | `rules/comment_names_declared_test.go` |
| A view aimed along a direction uses `viewpoint.Lens.Facing`, never a target set to a point plus a direction, which float32 turns far from the origin; a view of a point sets Target to the point | `rules/aimed_views_test.go` |
| An error carries a code, defined once in its package's `errors.go`, named by a test of that package and found on the troubleshooting page | `rules/error_codes_test.go`, `rules/error_codes_defined_test.go` |
| A test checks an error's code with `errors.Is`, as a program would, not with `==` | `rules/error_codes_compared_test.go` |
| A problem a frame reports (the painter's `Report`) is a coded error, not text | `rules/coded_reports_test.go` |
| Every relative link of the README and `docs/` leads to its file, and to its heading | `rules/docs_links_test.go` |
| No source file passes 400 lines (a test file may), no package 25 files, outside the author's hand-written folders and files (`rules/function_length_test.go` lists them); an exported name of an `internal/` package is used by another package | `rules/structure_rules_test.go` |
| Names are whole words: none of one or two letters but the axes (`x`, `y`, `z` and a quaternion's `w`), `err`, `_` and short English words (`at`, `to`, `up`), and no abbreviations (`pos`, `config`, `id`) | `rules/structure_rules_test.go` |
| What runs every frame or every key allocates nothing (frame loops, input, the 3DS, Android, browser and headset frames) | `AllocsPerRun` tests beside each path |

## Building and testing

You need Go (the version in `go.mod`) and the headers of [troubleshooting](7-troubleshooting/1-building-and-opening-a-window.md#building).

```sh
gofmt -l .        # prints nothing when everything is formatted
go vet ./...
go test ./...
```

Tests that need OpenGL open a hidden window, and skip themselves without a display. To run them on a
computer with no screen, use Xvfb (`xvfb-run go test ./backend/opengl`), as the CI does. Some tests take
the screen: a window put on the whole screen and back, or the visor run as a person runs it. They
run only when asked, on a desktop or under Xvfb:

```sh
GO_RENDERER_SCREEN_TESTS=1 xvfb-run -a go test ./window/desktop ./cmd/visor
```

Each test file holds the tests of the source file it is named after. The ground index's tests are
in `scene/ground_test.go`, beside `scene/ground.go`. A variant for one platform keeps its suffix:
the tests of a file ending in _linux.go, or of a plain one on Linux only, end in _linux_test.go.
Only a package's runnable examples, in `scene/example_test.go` and its like, and the guards in
`rules/` test no one file.

The examples in `*_test.go` (`ExampleFlatRenderer`, `ExampleState_Pressed`…) are the guides' code:
if a guide's code changes, change its example.

The tutorial's code is checked the same way. A test puts each lesson's program together from its
page, bonus and final challenge included, and builds it in a module of its own. The guides'
whole programs, every Go block that starts with `package main`, are built beside them. It builds
the viewer's cgo, so it runs only when asked:

```sh
GO_RENDERER_TUTORIAL_TESTS=1 go test ./rules -run Tutorial
```

With a screen as well (`GO_RENDERER_SCREEN_TESTS=1`, under `xvfb-run -a` without a display), it
also draws each lesson's picture from its program. It checks it against the one the page shows, as
CI's tutorial job does.

Some tests keep a file they made, and write it again when asked, after a change on purpose. Look
at what they wrote before committing it:

| Flag | Writes |
|---|---|
| `go test ./backend/opengl -run 'Texture\|LavaShading' -update` | the reference pictures in `backend/opengl/testdata`: the tinted textures and the lava shading |
| `go test ./gltf -run TutorialsIsland -update-island` | lesson 6's `docs/3-the-quest/island.glb` |
| `GO_RENDERER_TUTORIAL_TESTS=1 xvfb-run -a go test ./rules -run Tutorial -update-tutorial-pictures` | every lesson's picture, drawn from its code |

After changing a public name or its comment, regenerate the reference:

```sh
python3 docs/5-reference/generate.py
```

After adding a package, or an import between two of them, write the floors of the architecture
guide again. `rules/architecture_test.go` fails until they hold:

```sh
python3 docs/4-guides/floors.py
```

### What the CI checks

`.github/workflows/test.yaml` runs on every push and pull request:

| Job | Checks |
|---|---|
| `test` | `gofmt`, `go vet ./...` and `go test ./...` on Ubuntu, with the OpenGL, X11 and Wayland headers, under Xvfb with Mesa's software driver and `GO_RENDERER_SCREEN_TESTS=1`, so the tests that draw and those that take the screen run |
| `tutorial` | the tutorial's build test (`GO_RENDERER_TUTORIAL_TESTS=1`): every lesson, bonus, Get started's first scene and the guides' whole programs, built from the pages; under Xvfb with `GO_RENDERER_SCREEN_TESTS=1`, each lesson's picture drawn from its program and compared with the page's |
| `browser` | `go vet` with `GOOS=js GOARCH=wasm` of every package a web page uses, then their tests under Node, twice (`-count=2`), so a test that leaves the page changed fails; `gltf` is left out, as one of its tests starts a child process |
| `android` | `go vet` of `platform/android` and its packages for arm64, with the runner's NDK (`$ANDROID_NDK_LATEST_HOME`) |
| `nintendo3ds` | the shader binaries (`.shbin`) made again from their `.v.pica` sources with `go generate` and checked with `git diff --exit-code` and `git status --porcelain` (a binary changed, or made and not kept); then the 3DS programs (each `cmd/*/main.go` with a `//go:build nintendo3ds` line) built with the author's TinyGo (`0.42.0-3ds.2`, downloaded and checked against its checksum) in devkitPro's image, by the same step that checks the garbage of the planner, of the overlay and its font packages, and of `nintendo3ds` under TinyGo (`go test -timeout 20m -run UnderTinyGo ./platform/nintendo3ds`, which builds those programs and `platform/nintendo3ds/testdata/everypath`, a program that calls every export of `nintendo3ds`, with `-print-allocs`; holds each allocation, by its function and what it allocates, to code that runs when something is made or grows; and skips where TinyGo is missing, but fails here, where `GO_RENDERER_TINYGO_REQUIRED=1` says TinyGo must be there) |
| `thirty-two-bit` | `go test` with `GOARCH=386` of the plain-Go packages, where `int` has 32 bits as on the 3DS and older phones |

It does not build Metal (macOS), and nothing runs on a phone, a headset or a 3DS. A vet or a
build proves the code compiles there, not that it draws. A change to those parts is tried by
hand: say what you tried.

### Checking the other platforms

These commands catch most mistakes before a device is at hand. Each needs its own tools, described
in the platform's guide.

```sh
# a web page: vet what a page can import, then run its tests under Node (the CI does both)
GOOS=js GOARCH=wasm go vet ./platform/browser ./cmd/web-island ./cmd/web-emoji ./backend/gles ./input \
  ./draw2d ./graphics ./viewpoint/... ./failure ./gltf ./immediate ./window ./scene/... ./internal/... \
  ./overlay/... ./water/...
GOOS=js GOARCH=wasm go test -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" -count=2 ./platform/browser ./backend/gles \
  ./input ./draw2d ./window ./graphics ./viewpoint/... ./scene/... ./internal/... ./overlay/... ./svg ./failure ./water
# 32-bit: the 3DS and old phones have a 32-bit int (the CI runs this too)
GOARCH=386 go test ./backend/gles ./internal/... ./overlay/... ./gltf ./water/... ./input ./scene/... ./failure \
  ./platform/nintendo3ds/... ./platform/android/internal/...
# Android: vet with the NDK's compiler for 64-bit ARM (API level 29 here; the CI does too)
CC=<ndk>/toolchains/llvm/prebuilt/linux-x86_64/bin/aarch64-linux-android29-clang \
  GOOS=android GOARCH=arm64 CGO_ENABLED=1 go vet ./platform/android/... ./overlay/...
# the Nintendo 3DS: build a program with TinyGo's nintendo3ds target (the CI builds all five)
tinygo build -target=nintendo3ds -o triangle.3dsx ./cmd/triangle3ds
```

Building and installing an app is in [on Android](4-guides/6-android.md#building) and
[on the Nintendo 3DS](4-guides/8-3ds.md#building). A vet or a build proves the code compiles for
the platform, not that it draws: say so when you send the change.

`.github/workflows/publish-docs.yaml` publishes `docs/` as a website on every push to `main`.

## Hand-written and AI-written code

Part of this project is written by hand by its author, and part by an AI assistant under his
direction. In the author's words:

> I write most of my code by hand, so I want to be clear about where AI was used here.

- **Hand-written (May 2026):** the immediate-mode `Renderer` contract, the `software`, `vulkan`,
  `metal` and `webgpu` backends, the `graphics` maths and the first OpenGL work. Do not change
  them further without asking the author. In December 2026, with his permission, the AI's rounds
  of simplification changed `backend/metal` too.
- **Written by an AI assistant (Claude, by Anthropic) under the author's direction, since
  September 2026:**
  - the retained scene (`scene`), the glTF loader, and the OpenGL scene renderer. That renderer
    covers sky, shadows, water, instancing and levels of detail. It also covers the overlay of
    labels and notices with its font and icon atlas in `overlay`, and the 2D draw lists of
    `draw2d` it paints. Then `camera`, `input`, `viewer`, `cmd/visor` and the documentation in
    `docs/`. It also extended `graphics`, `loaders` (now `gltf`) and the first `models` package;
  - since October 2026: the shared window loop (now `window/desktop`), the frame planning both
    scene renderers share (`internal/sceneplan`), and the sample island (`scene/sample`). Also the
    Metal renderers in `backend/metal/`, flat and 3D: `FlatWindow`, `FlatRenderer`, `SceneWindow`,
    `SceneRenderer`, the Objective-C files and the translated shaders. They sit next to the
    hand-written `metal` stubs, which it left as they were;
  - the first step towards browsers and phones: the OpenGL ES renderers (`gles`), the browser
    canvas and loop (`platform/browser`), and the Android activity and loop (`platform/android`,
    with its C). Also the shared clock (now in `window`) and `cmd/web-island`. Later came emoji in a
    page (`cmd/web-emoji`), and the screen reader's side on Android
    (`platform/android/screenreader*`, with the Java class in `platform/android/java`). Then the
    phone's own emoji on Android (`platform/android/emoji*`, with `EmojiPicture.java`), and the file
    chooser on Android (`platform/android/files*`, with `FileChooser.java`). And the first drawing
    on the Nintendo 3DS (`platform/nintendo3ds`, with its C, and `cmd/triangle3ds`);
  - on 2026-10-22, with the audit, the error codes (`failure`) and what the shaders agree on
    (`internal/shading`); from October 2026, the other 3DS programs (`cmd/*3ds`);
  - in November 2026, the SVG reader and drawer (`svg`) and headsets through OpenXR (`openxr`,
    in Go for Meta Quest since v0.5.0);
  - in December 2026, fitting uploads to small devices (`internal/fitting`), and each renderer's
    own GPU handles (`internal/handles`, with `Made`, the GPU objects deleted once their thing is
    collected). Also Unicode's grapheme cluster rules
    (`internal/grapheme`), and the dead keys' composer, moved out of `android` (now
    `platform/android/internal/deadkeys`). The viewpoint's maths moved out of `camera`
    (`viewpoint`). Water moved out of the core into its own packages (`water`, `water/waterfile`).
- **Hand-written parts, refactored by the AI at the author's request (2026-10-22):** the
  `Renderer` contract and `models`, split into `immediate`, `window` and the camera's `Lens`
  (`viewpoint.Lens` since December 2026). Also the `graphics` maths (`Vec4`/`Mat4` became
  `Vector`/`Matrix`), and the first OpenGL work (`opengl.Window`, `opengl.Renderer`). And
  `gltf.LoadModel`, the small program now in `cmd/triangle`, and the stubs. The refactoring gave
  them whole-word names, comments, and coded errors instead of panics and prints. This refactoring is
  pending his review.
- **AI-written work** goes on a `feature/…` branch, never on `main`. Its commits end with a
  `Co-Authored-By: Claude` line, and the author merges it after review.

**Status: pending thorough review.** The code compiles and its tests pass, but the author has not
yet reviewed it line by line. Treat it as a working draft, not as code he vouches for.

## Proposing a change

A small fix goes straight to a pull request. A change that spans several files or sessions starts
as a **proposal** in `docs/proposals/`, numbered in order:

| Part | What it says |
|---|---|
| Status | Proposed, approved or built, with the author's approval of the proposal and of the plan |
| Why | The problem, with facts |
| What | A table of requirements, each with an id (R1, R2…) and how it is checked |
| Out of scope | What it will not do |
| Open questions for the author | The decisions only he can take |
| Result | What was built, filled in at the end |

The author approves the proposal before a plan is written, and the plan before code. The first
one is [towards version 1.0](proposals/1-towards-version-1.md).

## Writing docs

Pages are for people: one task per guide, the shortest working code first, short sentences, and a
picture where something is spatial. Every code block runs as shown. Update the docs in the same
commit as the behaviour they describe.
