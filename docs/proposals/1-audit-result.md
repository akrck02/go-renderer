# 1. The audit before 1.0: what was done

> What followed [the audit before 1.0](1-audit.md): task T4 of [proposal 1](1-towards-version-1.md),
> phases A to D of the audit's [order proposed](1-audit.md#order-proposed).

## Phases A and B: what was done (2026-10-22)

**A — nothing breaks, frame cost first.**

- **No frame allocates.** Planning the sample island (the water's nodes are kept) makes no
  garbage. Nor does laying out the overlay (labels sorted with `slices.SortStableFunc` into a
  reused buffer). Nor does an OpenGL 2D frame with lights and a blurred backdrop (what GL fills
  through a pointer lives in the renderer; vertices go to GL as a pointer to their first value). Each has a
  `testing.AllocsPerRun` test; the numbers are in the
  [proposal towards 1.0](1-towards-version-1.md#measurements-after-phases-a-and-b-2026-10-22).
- **Error codes** in every AI-written package, each in its `errors.go` with a test:
  `overlay.font-not-read`, `opengl.framebuffer-incomplete`, `windowloop.not-on-main-thread`,
  `gles.shader-not-compiled`/`program-not-linked`, `draw2d.invalid-colour`/`image-not-decoded`,
  `loaders.file-not-read`/`invalid-gltf`/`unsupported-accessor`/`image-not-decoded`,
  `viewer.invalid-point`/`unknown-backend`, `metal.unavailable`/`shader-not-compiled`/
  `nothing-captured`, `browser.canvas-not-found`/`webgl2-missing`, `android.video-not-opened`,
  `ctr.screen-not-opened`/`invalid-shader`/`invalid-vertices`/`out-of-linear-memory`.
  `metal.ErrUnavailable` stays as a deprecated alias of `metal.Unavailable` (Go UI checks it);
  `browser.ErrNoCanvas` and `ErrNoWebGL2` were used by nobody and were replaced.
- **No printing in AI-written library code.** Problems a frame works around go to
  `overlay.Painter.Report`: the program's `Warn` when it sets one, otherwise the default `slog`
  logger, which the program chooses. The viewer shows the walking speed and the fall back from
  Metal as notices. (On the 3DS, `log/slog` adds about 42 KB to a `.3dsx`.)
- **Comments** on every public name of the AI-written packages; tests call their `*testing.T`
  `test`; the overlay's `Audit…` benchmarks are named for what they measure.
- **Repository.** `.gitignore` covers `.env`, `out/` and `.3dsx` builds. The compiled `.shbin`
  shaders stay in git: `go:embed` needs them, and a program importing `ctr` should not need
  devkitPro. `go generate ./ctr` assembles them again with picasso, byte for byte the same.

**B — a smaller API, nothing broken outside.**

- `sceneplan` is `internal/sceneplan`.
- The OpenGL shader sources live in `opengl`, unexported; what every backend's shaders agree on
  (`SharpPictureOffset`, `AmbientLight`, the backdrop blur's weights) is `internal/shading`.
  `graphics` keeps the maths (and the author's `shaders.go`).
- `windowloop` no longer re-exports `frameloop`'s clock.

Go UI and go-engine build and pass their tests against this branch (desktop, WebAssembly and
Android vetted; a go-engine game built for the 3DS).

**Not done in A and B, and why.**

- *Phase C (breaking):* fonts as an option of `NewPainter`. The global `UseFonts`, and
  `FontFolders`/`PrebuiltCharacters` read at import, would have to go, and Go UI calls
  `UseFonts`. Also `draw2d.Hex` → `MustHex`; `scene.ColorFromHex`, `DefaultNoticeSeconds`; the rest of
  the order's third step. Test names as sentences (`TestRectIntersect`…) wait for each package's
  rewrite.
- *Not breaking, but not API:* splitting `windowloop.Run` and its tests (R7), `camera.Plan`'s
  magic numbers.
- *Phase D (the author's code), left as it was:* the panics and prints of `opengl/opengl.go`,
  `opengl/window.go` and `opengl/renderer.go`. There, `CompileShader`, `LinkProgram` and the
  texture loader return text errors, call `log.Fatalf` or panic. Also `loaders.LoadGLB`'s prints
  and text error; the `metal` stub's "Graphics API not implemented yet!"; comments on the public names of
  `models`, `graphics` (`space.go`, `shaders.go`), `opengl/renderer.go` and the stubs; the root
  `main.go`. Two AI-written lines inside `opengl/opengl.go` were changed: `StartLoop`'s
  main-thread error (marked for codes above) and its calls of `windowloop`'s clock, now
  `frameloop`'s.

## Phases C and D: what was done (2026-10-22)

**The author's decisions** (2026-10-22, "arreglalas todas"): phase C in full. Phase D on his own
code, which he explicitly authorised:

- `Vec4`/`Mat4` (and any shorthand like them) become `Vector` and `Matrix` with x, y, z, w kept;
- one- and two-letter names become words;
- `models` is dissolved by meaning (`camera.Camera`; `Application` split into the window's
  options, the callbacks and the state, with the smallest API);
- the `Renderer` contract stays, cleaned (names, comments, coded errors), its four stubs returning
  their not-implemented codes;
- the panics, `log.Fatalf` and prints of `opengl.go`, `window.go`, `renderer.go` and `LoadGLB`
  become coded errors; `LoadGLB` is split;
- the root `main.go` loses its panic and gains a `-backend` flag; the Metal stub returns a code;
- every public name has a comment;
- `gles`'s GL vocabulary gets readable names, the GL name in each comment.

On the 3DS the warning channel must not link `log/slog` (about 42 KB a `.3dsx`). And,
over everything: never slower nor allocating more than the *After A/B* column, and no frame
allocates.

**C — breaking, AI-written.**

- `overlay.UseFonts` and `FontFolders` are gone. `NewPainter(Fonts)`, `NewMeasurer(Fonts)` and every
  renderer that paints text take an `overlay.Fonts`. Its zero value is the default, and its
  `Folders` say where the system's fonts are (`DefaultFontFolders()`). Nothing is read or built at
  import; two windows can draw in two fonts.
- `draw2d.Hex` is `MustHex` (Go's name for "panics on a bad constant"); `draw2d.Rect` is `Rectangle`.
  `scene.ColorFromHex` is gone (`draw2d.ParseHex` reads the short `#rgb` too).
  `DefaultNoticeDuration` is `DefaultNoticeSeconds`; the material kinds end in `Kind`
  (`LitKind`…), as `draw2d`'s do.
- `input.State` keeps what programs read; what backends write is on `state.Feed()`, a value that
  costs nothing (tested). The sticks are `Stick()` and `RightStick()`;
  `MultiClickDistancePixels` says its unit.
- `viewer.Run(world, options, title, update)`: no `loadingTime` (it is `Measure.LoadingTime`).
  `Options` has `Start`, `Rendering` and `Measure`; a benchmark writes to `Measure.Output`; the
  `Usage` constant is gone (the flag set lists the flags).
- `ctr` is `nintendo3ds`, with generic names: `OpenScreen`, `OpenSecondScreen`,
  `SecondScreenWidth`, `DepthSlider`, a reading's `Stick`/`RightStick`, `GPUMatrix`. One way each:
  `Reading.Pressed` (no `ButtonsPressed` nor `Controls.Pressed`), `BeginFrame`/`EndFrame` (no
  screen copies, no `BeginStereoFrame`). The 3DS examples' `main`s are split.
- `windowloop.Run` is a loop of small steps, tested (the resize follower, drawing on demand, when a
  frame is due, the title's count). The frames per second appear in the title only when the
  application sets `ShowFramesPerSecond`.
- `camera.Plan` is `camera.Map`; its numbers and the orbit's are named; the constructors take
  `float32`.
- `loaders.ParseSceneGLB` is `ReadScene(io.Reader)`.
- `android.Notify` takes its `Channel` (`MessagesChannel()`); the palettes' tones are private.
- Test names read as sentences where they did not.
- On the 3DS the overlay warns with a line on the console instead of `log/slog`.

**D — the author's code, refactored at his request.**

- `graphics.Vector` and `graphics.Matrix`, whole words inside (`radians`, `column`, `result`,
  `fieldOfViewRadians`); `Move` works in place; `Inverse` says when it fails; a test per
  transform. The author's shader sources moved into `opengl`, unexported.
- `models` is gone: `window.Application` (`Options`, `Callbacks`, and the state: `Input`,
  `Renderer`, `Camera`, `Stop`, the matrices), `window.Backend` (`Run`, `Draw`; was `GraphicsApi`
  with `StartLoop`), `immediate.Renderer`/`Mesh`/`Model`, `camera.Camera`
  (`FieldOfViewRadians float32`, named defaults). The backend enumeration is gone: its only user
  was `main.go`, which now maps the `-backend` flag to a backend.
- The contract: `RenderObject` and `RenderModel` (were `Render3dObject`, `Render3dModel`),
  `centre` for a rectangle's or picture's position, a comment on every method. Every backend is
  `<backend>.Window` and `<backend>.Renderer`; the stubs, Metal's included
  (`metal.not-implemented`), return their codes, tested.
- OpenGL: `opengl.Window` returns `opengl.window-not-opened`, `context-not-started`,
  `shader-not-compiled`, `program-not-linked`, `frame-not-saved`. No panic, `log` or print. The
  hidden arrow-key and WASD camera is gone. The window fills the renderer and defaults itself.
  `SaveFrame` reads, flips and encodes in three functions. The immediate renderer keeps its
  buffers (a shape allocates nothing on the Go side) and says `opengl.not-implemented` for the
  shapes it cannot draw yet, instead of drawing nothing silently. The unused `newTexture` (the
  `log.Fatalf`) is gone.
- `loaders.LoadModel` (was `LoadGLB`) is built on the glTF reader: small functions, every component
  type, no prints, coded errors.
- `main.go`: `-backend opengl|software|vulkan|metal|webgpu`, errors returned and shown; the camera
  steps back so the triangle shows.
- `gles.Functions` reads in words (`SetUniformInteger`, `SetTextureImage`,
  `DescribeVertexAttribute`), each comment naming the OpenGL ES function.

**Performance.** Every benchmark was run again ([*After C/D*](1-towards-version-1.md#measurements-after-phases-c-and-d-2026-10-22)).
Two had grown by 1–23 % from changes elsewhere in the binary, and were won back with real work:
ordering a list's commands and moving a box's corners. Clipping quads now keeps those wholly
inside the clip without copying them. A character is looked up once in its own face instead
of twice. A busy application frame paints in 124 µs (149 at A/B). No frame allocates, and the
tests that say so pass.

**3DS size.** The `.3dsx` files, before → after:

- `triangle3ds` 458 444 → 412 712 bytes;
- `island3ds` 518 028 → 472 092;
- `lamps3ds` 506 904 → 460 868;
- `lights3ds` 2 272 004 → 2 137 272.

That is 43–135 KB less each, most of it `log/slog`.

**Not done, and why.**

- *`android`'s platform services in a package of their own* (notifications, sharing, links,
  haptics, video, palettes). Their C talks to the activity's JNI side; moving it across two cgo
  packages means sharing C symbols and the Java VM between them. That builds, but can only be
  proved on a phone, and no device was at hand. The mutable globals the audit named are gone.
- *Metal*: the darwin files were changed by hand and read twice, but they cannot be compiled here
  (no macOS SDK): they need a build on the author's Mac.
- *`draw2d.Command.Text` doubling as an icon's name* is documented, not split: a second field would
  add 16 bytes to every command.

**Since (2026-10-22, the author's decision):** `camera.Camera` is `camera.Lens`: the package keeps its name, nothing repeats it, and a game's variables called `camera` no longer hide the package.

---

[← The audit](1-audit.md)
