# 1. Go Renderer towards 1.0

> Status: building · Author's approval: proposal ☑ (2026-10-22, with the decisions below) plan ☑ (2026-10-22, "Si")

## Why

Go Renderer is an educational experiment at v0.2.0. Games and libraries (Go UI, go-engine) already
build on it, so a version they can trust would help them. Today nothing promises that:

- **Little is checked automatically.** Until this branch, no workflow ran the tests. The OpenGL
  scene renderer is never checked by a program: its tests skip without a display, and a frame
  that came out wrong would pass.
- **Stub backends.** `software`, `vulkan` and `webgpu` are hand-written beginnings of the
  immediate-mode contract: every call returns "Graphics API not implemented yet!". A newcomer cannot tell that from the folder list.
- **Metal is tried by hand.** It runs on the author's Mac only, and newer SDKs (macOS 27)
  deprecate `MTLStorageModeManaged`, which its textures use.
- **No releases since v0.2.0.** Paths, strokes, fullscreen, pads and `DrawOver` landed on main
  since; nothing says what may break between versions.
- **AI-written parts are pending review.** The README says so; a 1.0 should not.
- **Central packages are thinly tested.** Coverage of `windowloop` is 6 %, `graphics` 46 % and
  `scene` 50 %.

## What

| Id | Requirement | Check |
|---|---|---|
| R1 | Format, vet and tests run on every push and pull request, and the browser packages are vetted for WebAssembly | `.github/workflows/test.yaml` runs green. **Done by `feature/docs-and-ci`** |
| R2 | The OpenGL scene renderer is tested automatically: frames of the sample island drawn under Mesa without a display (Xvfb or a surfaceless context), or by a software painter, compared with reference pictures within a tolerance | a CI job that draws and compares; a test fails when a pass is broken on purpose |
| R3 | Each stub backend (`software`, `vulkan`, `webgpu`) is implemented, removed, or marked unavailable with an error code and a line in the docs. They are the author's hand-written code: he decides which | the author's decision recorded here; the docs' backend table says the state of each |
| R4 | Metal is tried on a real Mac before each release, and builds without deprecation warnings on the newest SDK (`MTLStorageModeManaged` replaced where it is deprecated) | a checklist line in each release's notes; a clean build log on macOS 27 |
| R5 | Releases are tagged with notes, and 1.0 names what stays stable (the `Renderer` contract? `scene`, `draw2d`, `input`?) and what may still change. This ties to go-engine's [proposal 14](https://github.com/akrck02/go-engine/blob/main/docs/proposals/14-stable-releases.md), which needs Go Renderer released first | the release page; a page on what 1.0 promises |
| R6 | The author reviews the AI-written parts listed in the README, and the *AI disclosure* says what was reviewed | the README's disclosure, updated |
| R7 | The central packages are tested where a test proves behaviour (`windowloop`'s fullscreen and pads, `graphics`' transforms, `scene`'s bounds and instances); no tests written only to raise a percentage | the new tests' names say what must be true; coverage is reported, not targeted |

## Out of scope

- New features (fills of paths, areas in Metal and the browser): 1.0 is about trust, not reach.
- Building Android and the 3DS on every push: they need the NDK and a TinyGo fork; go-engine's
  proposal 14 covers them for the whole family.
- Changing the hand-written `Renderer` contract or backends without the author.

## Decisions

The author's answers (2026-10-22):

1. **The stub backends** (`software`, `vulkan`, `webgpu`) stay, to be built later. The docs say so,
   and every function returns an error that says it is not implemented, with a code.
2. **What 1.0 promises: every package.** So every package first passes an audit against the
   author's guidelines (llm-guidelines), and its API is made simple and efficient.
3. **Frames in CI:** Mesa's software driver under Xvfb.
4. **The review:** the author reviews every AI-written part once the audit is done and what it
   asks is simplified or rewritten.
5. **The Mac:** a MacBook Air M4, where Metal has been tried so far.

And above all: **performance and a simple API (developer experience) are imperative.** Every
change of this proposal is weighed by both: an API a newcomer reads in minutes, and frames that
cost no more than today, measured.

## Design

**One error package.** Go Renderer has no error codes today (33 files build errors from text). A
small package, `failure` as in go-engine (`Define`, `Wrap`, codes compared with `errors.Is`), is
shared by every package; each declares its codes in its own `errors.go`. The stub backends return
`<backend>.not-implemented`.

**The audit, before any rewrite.** A reviewer reads each package against llm-guidelines: names,
size of functions, early returns, error codes, generic names, nothing allocated per frame,
comments, tests that prove behaviour, docs. It also reads it against the two imperatives: is the
API the smallest that does the job, and what does a frame cost. Its findings go in one document,
`docs/proposals/1-audit.md`, package by package, each finding with a severity and what to do.
Nothing is changed while auditing: the author reads the findings and the plan of each package
before it is rewritten.

**Measured performance.** Before rewriting, the benchmarks that exist (34) are run and kept as a
baseline. New ones are added where a frame's hot path has none (the scene renderer's frame, a 2D
list of three hundred controls, a pad's reading). A change that makes a frame slower or allocate more
does not merge.

**Frames compared in CI.** A test draws the sample island and a 2D list under Xvfb with Mesa
(llvmpipe) and compares them with reference pictures in the repository, within a tolerance. A
pass broken on purpose fails it. The CI installs Mesa and runs it under `xvfb-run`.

**Metal.** The AI-written Metal renderers use `MTLStorageModeShared` where `Managed` is deprecated
(it does nothing on Apple silicon); the author's hand-written stubs are left as they are. The
release checklist names the MacBook Air M4.

**1.0's promise.** A page, `docs/6-project/3-version-1.md`, says that every package is stable from
1.0. It says what that means (no breaking change without a major version), how a change is deprecated
first, and that releases carry notes (go-engine's proposal 14).

## Tasks

- [x] T1 — the `failure` package. The stub backends return `<backend>.not-implemented`. The docs' backend table and each stub's page say they come later · R3 · a test per stub that every function returns its code
- [x] T2 — baseline benchmarks, and new ones for a frame's hot paths · `*_bench_test.go` · imperatives · the numbers kept [below](#measurements-the-baseline-2026-10-22)
- [x] T3 — the audit, every package, findings in [`docs/proposals/1-audit.md`](1-audit.md) (written 2026-10-22; awaits the author) with a plan per package · all · R6, R7. **Stop: the author reads it and approves each package's plan**
- [ ] T4 — rewrite package by package as the audit's approved plans say, each with its tests and docs, never slower nor allocating more than the baseline · per package · R6, R7. Tests, benchmarks against the baseline
  - Phases A and B of the [audit's order](1-audit.md#order-proposed) approved by the author for every package (2026-10-22, "Si"). A: no breaking change and a frame's cost first. B: a smaller API that breaks nothing outside. Phases C (breaking, AI-written) and D (his hand-written code) approved too (2026-10-22, "arreglalas todas"). The decisions are recorded in the audit's [phases C and D](1-audit-result.md#phases-c-and-d-what-was-done-2026-10-22): all of C. In D: `Vector`/`Matrix` and whole words, `models` dissolved by meaning, the contract kept but cleaned. Also coded errors instead of panics and prints, `LoadModel` in small functions, a `-backend` flag, readable `gles` names. And on the 3DS a warning path that does not link `log/slog`. Never slower nor allocating more than the *After A/B* column.
- [ ] T5 — frames compared in CI under Mesa · `opengl`, `.github/workflows` · R2 · the job; a broken pass fails it
- [ ] T6 — Metal: `MTLStorageModeShared` where deprecated · `metal` (AI-written parts) · R4 · builds clean on the newest SDK (on the author's Mac); checklist line
- [ ] T7 — the 1.0 page, error codes in the troubleshooting chapter, the README's status · docs · R5 · the pages
- [ ] T8 — the author's review of every AI-written part; the AI disclosure updated · R6 · the README

## Result

Building. R1 is done. T1 added the `failure` package and the stub backends' codes. T2 kept the benchmarks' baseline [below](#measurements-the-baseline-2026-10-22). T3's [audit](1-audit.md) is written. The author approved its phases A and B, which are [done](1-audit-result.md#phases-a-and-b-what-was-done-2026-10-22): no frame allocates, AI-written errors have codes, and `sceneplan` and the shader sources left the public API. Phases C and D, approved the same day, are [done](1-audit-result.md#phases-c-and-d-what-was-done-2026-10-22) too, pending his review. The API speaks in whole words, `models` is `window`, `immediate` and `camera.Camera`, `ctr` is `nintendo3ds`, and no library code panics or prints.

## Measurements: the baseline (2026-10-22)

Before the rewrite towards 1.0 ([proposal 1](1-towards-version-1.md)), every Go
benchmark was run and kept here, so a rewritten package can show it is no slower and allocates no
more. Run them again with:

```bash
DISPLAY=:95 go test -run xxx -bench . -benchmem -count 3 ./...   # any display works for opengl
```

Machine: AMD Ryzen 5 5600G (8 threads), Linux, Go 1.26.8; the OpenGL ones under Xvfb with Mesa's
llvmpipe, so their times measure the software driver, not a GPU. Each time is the median of three
runs. The four marked *new* were added for this baseline: a frame's hot paths that had none.

| Package | Benchmark | ns/op | B/op | allocs/op | After A/B: ns/op | B/op | allocs/op | After C/D: ns/op | B/op | allocs/op |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| `internal/sceneplan` | PlanningAFrameOfTheSampleIsland (*new*: `Plan` with shadows, after the first frame) | 2,262 | 288 | 2 | 2,190 | 0 | **0** | 2,187 | 0 | 0 |
| `internal/sceneplan` | UpdateThousandInstances | 367,029 | 12,568 | 0 | 364,487 | 12,587 | 0 | 354,031 | 14,189 | 0 |
| `internal/sceneplan` | RebuildGrid | 36,349,470 | 9,585,181 | 9 | 36,452,780 | 9,552,659 | 9 | 35,270,624 | 9,522,104 | 9 |
| `draw2d` | BuildingAListOfThreeHundredControls (*new*: shadow, rectangle, text and icon each) | 31,244 | 14 | 0 | 30,878 | 13 | 0 | 31,114 | 14 | 0 |
| `input` | ReadingAPadForAFrame (*new*: every button set and read, then `EndFrame`) | 19 | 0 | 0 | 19 | 0 | 0 | 16 | 0 | 0 |
| `opengl` | AFrameUnlit (a 2D list drawn and read back) | 690,528 | 182 | 3 | 700,047 | 130 | **0** | 696,341 | 131 | 0 |
| `opengl` | AFrameWithEightLights | 2,038,480 | 466 | 4 | 2,049,664 | 387 | **0** | 2,045,226 | 395 | 0 |
| `opengl/overlay` | PaintingTwoThousandCommands, was AuditPaint2000 (the overlay's frame) | 589,448 | 24 | 1 | 589,816 | 0 | **0** | 401,580 | 0 | 0 |
| `opengl/overlay` | PaintingAnApplicationFrame, hiddenRows=0 (was AuditRegisterPaint) | 149,075 | 24 | 1 | 148,771 | 0 | **0** | 124,021 | 0 | 0 |
| `opengl/overlay` | PaintingAnApplicationFrame, hiddenRows=1000 | 148,738 | 24 | 1 | 148,154 | 0 | **0** | 124,153 | 0 | 0 |
| `opengl/overlay` | FillingTheVerticesOfAFrame (was AuditFillVertices) | 105,612 | 0 | 0 | 105,346 | 0 | 0 | 105,343 | 0 | 0 |
| `opengl/overlay` | FillingPackedInstances (was AuditFillPacked) | 58,160 | 0 | 0 | 58,174 | 0 | 0 | 57,831 | 0 | 0 |
| `opengl/overlay` | ClippingQuads (was AuditClipQuads) | 268,652 | 159 | 0 | 267,548 | 153 | 0 | 157,550 | 90 | 0 |
| `opengl/overlay` | HashingAList (was AuditHashList) | 19,342 | 0 | 0 | 19,472 | 0 | 0 | 19,474 | 0 | 0 |
| `opengl/overlay` | SortingCommandsByLayer (was AuditDrawingOrder) | 793 | 0 | 0 | 639 | 0 | 0 | 494 | 0 | 0 |
| `opengl/overlay` | SortingAnApplicationFrameByLayer, hiddenRows=0 / 1000 (was AuditRegisterDrawingOrder) | 176 | 0 | 0 | 142 | 0 | 0 | 97 | 0 | 0 |
| `opengl/overlay` | PaintingALineOfText (was AuditRegisterTextLine) | 1,485 | 0 | 0 | 1,487 | 0 | 0 | 1,279 | 0 | 0 |
| `opengl/overlay` | FindingAGlyph (was AuditRegisterHasGlyph) | 57 | 0 | 0 | 56 | 0 | 0 | 39 | 0 | 0 |
| `opengl/overlay` | RasterisingAGlyph (once per new glyph) | 2,916 | 390 | 2 | 2,944 | 390 | 2 | 2,932 | 390 | 2 |
| `opengl/overlay` | MakingAShadowMask (once per new shadow size) | 175,587 | 6,592 | 2 | 175,540 | 6,592 | 2 | 176,060 | 6,592 | 2 |
| `opengl/overlay` | PrebuildingAFace (loading) | 2,212,267 | 877,105 | 413 | 2,216,968 | 903,106 | 413 | 2,231,749 | 899,324 | 413 |
| `opengl/overlay` | GrowingTheAtlas (loading) | 6,615,328 | 5,505,313 | 8 | 6,628,332 | 5,505,313 | 8 | 6,639,473 | 5,505,313 | 8 |

What it says, in short:

* **Planning a frame is cheap** (about 2 µs for the sample island) but still allocates twice. A
  frame of the 2D overlay allocates once (24 B), and an OpenGL frame three or four times. Those are
  the allocations per frame the rewrite should bring to zero.
* **A busy interface costs ~31 µs to describe** (300 controls) and ~150–590 µs to lay out: layout,
  not description, is where the 2D frame's processor time goes.
* **Rebuilding an instance grid** (36 ms, 9.6 MB) happens when instances change, not every frame;
  moving a thousand instances is 0.37 ms with no allocation.
* There were 18 benchmarks before (not the 34 the proposal counted: several names repeat with
  sub-cases). The overlay's were named `Audit…` from an earlier review, and are now named for what
  they measure.

### Measurements after phases A and B (2026-10-22)

The *After A/B* columns are the same benchmarks once [the audit's](1-audit.md)
phases A and B were done, measured the same way. **No frame allocates any more.** Planning the
island, laying out the overlay and drawing an OpenGL 2D frame (with lights and a blurred backdrop)
make no garbage. A test in each package (`testing.AllocsPerRun`) keeps it so. The times did
not move beyond the runs' noise (about 2 % for the OpenGL frames, which measure Mesa's software
driver). The OpenGL frames still report about 130–390 bytes per frame and no allocation. Their
first frame is measured with the rest and grows the vertex buffers once, spread over every frame.

### Measurements after phases C and D (2026-10-22)

The *After C/D* columns are the same benchmarks once the audit's phases C and D were done, measured
the same way (`-count 3`, the median). Phases C and D were about names and errors, not speed, but
the imperative held: nothing may be slower or allocate more than *After A/B*. Two benchmarks had
grown from changes elsewhere in the binary (ordering commands by layer, +23 %; updating instances,
+1 %). Three more grew by under 1 % (painting a frame and a line of text, clipping). Each was
compared with the *After A/B* commit in the same session. Each was won back with real work rather
than waved off as noise:

* **Ordering commands** writes the order in place and checks the layers without a branch on the
  index: 488 ns from 639.
* **Moving a box's corners** skips the matrix's fourth row (a point's w is always 1). Updating a
  thousand instances takes 352 µs from 364, and rebuilding the grid 35.3 ms from 36.5.
* **Clipping** keeps a quad wholly inside the clip where it is, instead of copying it twice: 157 µs
  from 268 for 10 000 quads.
* **Finding a glyph** looks a character up once in its own face, not twice: 39 ns from 56. A line
  of text paints in 1.28 µs from 1.49, a busy application frame in 124 µs from 149, two thousand
  commands in 400 µs from 590.

The OpenGL frames measure Mesa's software driver and move by about 2 % from run to run either way.
Compared with the *After A/B* build in one session they are the same. So are building a draw list
and the loading benchmarks (prebuilding a face, a shadow mask, growing the atlas). Those move by
under 1 % either way between runs. Some benchmarks make no allocation but report bytes
(`UpdateThousandInstances`' 12–14 KB, a frame's 13–14 or 125–134 B). Those bytes are their setup,
or the first frame's growth, spread over however many runs the benchmark chose. No frame allocates, and the
`AllocsPerRun` tests still say so.
