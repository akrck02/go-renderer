# 7. Water outside the core

> Status: built, pending review · Author's approval: proposal ☑ ("dale", 2026-12-16) plan ☑ ("apruebo el plan", 2026-12-16; build without commits)

## Why

The renderer's core knows what a sea is. `scene.Environment` has a `Water` (level, colours,
waves, an opaque floor, tides through `LevelVariation`, a shore fade). There are two material
kinds for water (`WaterKind` for a river, `WaterfallKind`). Every backend that draws a scene
(OpenGL, GLES, Metal, the 3DS) has water shading written into its scene shader. The planner draws
a "seabed map" of the ground seen from above, only so the water knows how deep it is. All of that
is about 20 files outside the tests.

Other engines keep water out of their core. Godot and Bevy do not ship it; three.js has it among
its add-ons; Unreal has it as a plugin. There, water is a material with its own shader, built on
what the core offers to any surface. Go Renderer's water should be the same: something a program
adds, built on things any other surface could use too. Then the core is smaller, and a newcomer
can read a scene shader without learning about tides first.

## What

| Id | Requirement | Check |
|---|---|---|
| R1 | The core packages (`scene`, `internal/sceneplan`, every backend, `gltf`, `viewer`) name no water. There is no `Water`, `LevelVariation`, `WaterKind`, `WaterfallKind`, `SeaSurface` or seabed map, and no shader kind for water | a rules test: no exported or private name, and no shader text, in those packages mentions water, sea, tide, seabed or waterfall |
| R2 | Water lives in its own package, which imports the core; the core never imports it | the rules test on imports, as for other packages |
| R3 | What the water package needs from the core is generic, and its documentation says so. It is one way for a material to carry its own shading, and one way to read the ground's depth below a surface. A material that is not water (lava, for example) could use both | a test draws a made-up non-water material through the same mechanism |
| R4 | A scene with the water package's sea, river and waterfall looks as it does today: waves, the shallow-to-deep colour, the shore fade, foam, tides, the floor under the sea, and the night's brightness | captures of the island sample in the viewer (OpenGL, GLES, software where it draws water), compared with today's. Captures that are not identical are listed, and a person looks at them |
| R5 | Metal and the 3DS still draw the sea, the river and the waterfall | darwin-check and the 3DS tests here; the author looks on the Mac and on the console |
| R6 | A `.glb` whose extras describe water still opens with its water in the viewer | test: `the island file opens with its sea` |
| R7 | The viewer's walking camera still cannot walk into the sea | the existing walk test, moved to wherever the sea is given to the camera |
| R8 | A frame without water costs no more than today, and a frame with water no more than 5% more | the frame benchmarks before and after, in the proposal's Result |
| R9 | Go Simulator draws its sea and tides through the new package (on its `dev` branch, committed, not pushed). The v0.5 migration page says, for each removed name, what replaces it | `downstream.sh` passes; the reference check passes |

## Out of scope

- New water features or a new look. This change moves water; it does not redesign it.
- Sky, fog, wind, clouds and the night. They are environment too, and could follow the same path
  later, but each is its own decision.
- A general plugin system. The core grows only the two generic pieces R3 names.

## Decisions

1. **The water package lives in Go Renderer**, beside the core, as three.js keeps its add-ons. The
   viewer, the island sample and glTF files use it, and Go Simulator imports it.
2. **Rivers and waterfalls go too**: they are water materials, and the reason to move them is the
   same as for the sea.

## Design

**Where water lives today.**

- `scene`: `Water`, `LevelVariation`, `WaterKind`, `WaterfallKind`, their change marks, and the
  island sample.
- `internal/sceneplan`: the plane and the floor, `SeaSurface`, `WaveLengthFor`, `ShallowColorOf`,
  `WaterGridDivisions`, the seabed map, and the harmonics' layout.
- Backends: water functions and nine uniforms in OpenGL's scene shader, the seabed and tide
  textures, GLES' `shadeWater`, Metal's copies and uniforms, and the 3DS' `waterLight`, sky
  reflection and its path in `scene.v.pica`.
- Readers: glTF's environment, tide and material-kind readers, and the viewer's `isUnderWater`.
- Go Simulator reads and writes the tide's angle (`bridge.go`, `apply.go`).

**Dependencies.** `graphics` ← `scene` ← `sceneplan`, `gltf` ← backends ← `viewer`. The new
`water` package imports only `scene`, `graphics` and `gltf`: like `scene`, it draws nothing. The
viewer's command, the sample and Go Simulator import `water`.

**The generic pieces in the core.**

1. **A material with its own shading.** `scene.Material.Shading` points to a `scene.Shading`. It
   has a name, and one source each for OpenGL, OpenGL ES and Metal. It also has a simple look for
   graphics chips without fragment shaders (the 3DS), up to eight parameters (`graphics.Vector`),
   up to two data textures (`scene.DataTexture`, the float grid the tides upload today) and three
   flags: it reads the ground's depth, it moves its vertices, fog makes it opaque.
   - Each backend splits its scene shader into three parts: a **prelude** of documented inputs
     (lighting, the sun, the sky's colours, the night's brightness, time, `groundHeightBelow`),
     a default **`surfaceShading`**, and **`main`**. A custom source replaces `surfaceShading`,
     and may replace `displaced(world)` too. Fog and gamma stay the core's.
   - OpenGL and GLES compile one program per shading, the first time it is drawn. Metal builds
     one library and pipeline per shading. The 3DS reads the simple look: its water path in
     `scene.v.pica` becomes a generic **sky sheen**, light that mixes towards the sky's
     reflection at grazing angles.
   - Drawing allocates nothing per frame: programs are kept in `Shading.GPU`, as meshes keep
     theirs.
2. **The ground's depth below a surface.** The seabed map becomes the **ground depth map**,
   drawn when a material in the frame asks for it. What it measures and how stay as they are.
3. **A node that follows the camera** (`Node.FollowsCamera`), a third piece that R3 did not
   foresee. The planner moves such a node horizontally under each camera. It is never culled,
   measured for shadows or measured for the ground's depth, and it is drawn last of its group,
   as the sea is today. Sky domes and endless ground could use it too.

**The water package.**

- `water.Sea` adds two nodes that follow the camera: the surface (a grid with small cells near
  the camera) and its dark floor. It fills the shading's parameters with the colours, depths and
  wave length, and its tide data texture with the harmonics.
- `Sea.SetTideAngle` writes one parameter, so nothing runs per frame. `Sea.LevelAt` keeps the
  processor-side sample that the walking camera needs.
- `water.River` and `water.Waterfall` are shadings that a material points to.
- **glTF.** `gltf.LoadScene(path, extensions...)` takes extensions passed in by the program, with
  no global registry and no `init`. An extension reads a material's extras and the scene's
  extras, with access to the file's accessors. `water.NewFileReader()` reads the same keys as
  today, so old files keep their sea.
- **Walking.** The viewer gets `Options.Blocked func(x, z float32) bool`. The viewer's command
  sets it from the sea.

**Alternatives not taken.**

- *One water package per backend* (`water/opengl`, `water/metal`…): four packages and cgo, for
  one idea.
- *Water moving its nodes every frame*: it breaks when one frame is drawn from several cameras,
  and it is easy to forget.
- *A planner plugin interface, or a registry of kinds*: a plugin system, out of scope, and
  hidden global state.

**Size.** The core loses about 900 lines and gains about 700, mostly the shading hooks in each
backend. The water package is about 900 lines, plus its tests. So the whole repository grows by
about 700 lines. What the core loses is four ideas: the sea, tides, the seabed and the water
kinds.

**Risks.**

- The 3DS' `.shbin` files must be built again with picasso, which this machine does not have.
- Metal is only type-checked here: it compiles on the Mac. Building a library when a shading is
  first met may make that frame a little late.
- Captures may differ by a hair where the shader's order changes. `GlowKind` is numbered
  again.
- Switching programs costs some time, which R8 measures.

## Tasks

- [x] T1. Measure the frame benchmarks, with water and without, before anything changes. Files:
  Result. Serves R8.
- [x] T2. Add `Shading` and `DataTexture` to `scene`, with their change marks. Files:
  `scene/shading.go`, `scene/data_texture.go`, `scene/changes.go`. Serves R3. Test: `a shading's
  data texture left dirty is listed as untaken`.
- [x] T3. Turn the seabed map into the ground depth map, asked for by a material. Files:
  `internal/sceneplan/ground_depth.go`. Serves R3. Test: `a frame with no surface that reads the
  ground's depth plans no ground depth map`.
- [x] T4. Add `Node.FollowsCamera`. Files: `scene`, `internal/sceneplan/commands.go`. Serves R3
  and R8. Test: `a node that follows the camera is drawn under it and casts no shadow`.
- [x] T5. Give OpenGL its shading hooks. Files: `backend/opengl/scene_shaders.go`,
  `backend/opengl/shading_programs.go`. Serves R3. Test: `a made-up lava shading draws through
  its own program and allocates nothing per frame`.
- [x] T6. Give GLES its shading hooks. Files: `backend/gles`. Serves R3. Test: `the lava shading's
  GLSL ES source joins the scene program`.
- [x] T7. Give Metal its shading hooks. Files: `backend/metal`. Serves R3 and R5. Test:
  darwin-check here, then the author on the Mac.
- [x] T8. Turn the 3DS' water path into the sky sheen. Files: `platform/nintendo3ds/shading.go`,
  `shaders/scene.v.pica`. Serves R5. Test: `a sheen material is shaded on the GPU`.
- [x] T9. Let `gltf` take extensions. Files: `gltf/gltf_extensions.go`. Serves R3. Test: `an
  extension reads a material's extras and the scene's accessors`.
- [x] T10. Add `Options.Blocked` to the viewer. Files: `viewer/cameras.go`, `viewer/options.go`.
  Serves R7. Test: `the walker is stopped where the program says it is blocked`.
- [x] T11. Write the water package: sea, river, waterfall, tides and errors. Files: `water/`.
  Serves R2 and R4. Tests: `a sea follows the camera and its floor lies below it`, `the tide
  raises the sea where its grid says`, `a frame with a sea allocates nothing`.
- [x] T12. Read water from glTF files, and tell the viewer where the sea is. Files:
  `water/file_reader.go`, `water/walking.go`. Serves R6 and R7. Tests: `the island file opens
  with its sea`, `the walker cannot walk into the sea`. Built as `water/waterfile/reader.go`
  (`waterfile.NewReader()`, its code `waterfile.invalid-tide`): with the reader inside `water`,
  the web island carried the glTF loader and passed its size limit.
- [x] T13. Switch the sample, the viewer's command and the 3DS and web islands to the water
  package. Serves R4. Test: captures before and after, the different ones listed for a person.
  `scene.Bounds` leaves out nodes that follow the camera, or the sea would frame the cameras.
- [x] T14. Delete the core's water and update the docs (lesson 3, the glTF extras guide, the
  architecture guide). Serves R1. Test: `go test ./...`.
- [x] T15. Add the rules test. Files: `rules/water_outside_the_core_test.go`. Serves R1 and R2.
  Tests: `no core package names water, sea, tide, seabed or waterfall`, `the core imports no
  water`.
- [x] T16. Port Go Simulator on its `dev` branch (commit, no push). Serves R9. Test:
  `downstream.sh`. The bridge finds the sea with `water.SeaIn` and leaves its two nodes out of
  the world's entities, as the environment's sea was; no other project used the core's water.
- [x] T17. Write the migration page. Files: `docs/6-project/3-moving-to-v0.5.md`. Serves R9. Test:
  the reference check.
- [x] T18. Measure the benchmarks again and fill Result. Serves R8: at most 5% more with water,
  no more without.

## Result

**Before** (2026-12-16, at `c1e4904`, before any task changed code). An AMD Ryzen 5 5600G with
OpenGL through llvmpipe (software, under `xvfb-run`), so the GPU's share is the processor's too.
Three runs of 100 frames each, `-count=3 -benchtime=100x`; every run allocated nothing.

| Benchmark | Package | Per frame |
|---|---|---|
| `BenchmarkDrawingTheSampleIsland` (with water) | `backend/opengl` | 52.2–52.7 ms |
| `BenchmarkDrawingTheSampleIslandWithoutWater` | `backend/opengl` | 39.3–39.5 ms |
| `BenchmarkPlanningAFrameOfTheSampleIsland` (with water, planning only) | `internal/sceneplan` | 2.86 µs |

`BenchmarkDrawingTheSampleIslandWithoutWater` was added for this measure: the island without its
sea, river and waterfall. On llvmpipe, water is about a quarter of the frame.

**After** (2026-12-17, the tree after T17, the same machine and runs). Every run allocated
nothing.

| Benchmark | Package | Per frame | Against before |
|---|---|---|---|
| `BenchmarkDrawingTheSampleIsland` (with water) | `backend/opengl` | 49.8–52.3 ms | the same or a little less |
| `BenchmarkDrawingTheSampleIslandWithoutWater` | `backend/opengl` | 39.0–39.1 ms | the same or a little less |
| `BenchmarkPlanningAFrameOfTheSampleIsland` (with water, planning only) | `internal/sceneplan` | 2.82–2.86 µs | the same |

R8 holds: the frame with water costs no more, and the one without costs no more. The planning
benchmark ran with Go's own count of frames, as in T1.

**Built and checked here**: the core without water (`scene`, `internal/sceneplan`, the OpenGL,
GLES and Metal backends, the 3DS, `gltf`, the viewer), about 1,230 lines fewer; the `water` and
`water/waterfile` packages; `rules/water_outside_the_core_test.go`; the migration page's section
[water moved out of the core](../6-project/3-moving-to-v0.5.md#water-moved-out-of-the-core);
Go Simulator's bridge. `gofmt`, `go vet ./...`, `go test ./...` under `xvfb-run`, the reference
generator, `platforms.sh`, `darwin-check.sh` (with only its known `shader_check_darwin.go:68`
line) and `downstream.sh` pass. The captures of the island by day and by night match those of
`e69ba43` within the noise two captures of the same build show.

**Not built here, for a person to look at**:

- Metal: type-checked only. The shading pipelines and the 496- and 272-byte uniform blocks
  must be built and looked at on the Mac.
- The 3DS: `shaders/scene.shbin` was patched in place (the uniform `waterLight` renamed
  `sheenLight`, the same length), as picasso is not on this machine. Build it again from
  `scene.v.pica` with picasso and look at the island on the console.
- The web island and Android: built and vetted, not looked at on a device.
- The new code is AI-written and pending review.

**Captures against `c1e4904`** (2026-12-17, R4). The island by day and by night, from three
cameras (far, shore, river), through OpenGL and GLES, drawn at `c1e4904` (the tree before the
change, in a temporary worktree) and at the tree after the review's fixes, with the same test
file. GLES draws at time 0 in both: `c1e4904`'s GLES had no time. Two runs of one build give
identical bytes. Those that differ:

| Capture | Pixels that differ | Largest difference |
|---|---|---|
| `gles-day-shore` | 6 | 34/255 |
| `gles-night-shore` | 6 | 13/255 |
| `gles-day-far` | 1 | 1/255 |
| `opengl-day-shore` | 1 | 10/255 |
| `opengl-night-shore` | 1 | 4/255 |

The other seven are identical. The viewer's own captures (`visor -capture -sample island`,
`night`) are not repeatable: two runs of one build differ by up to 149/255 over 6,174 pixels, and
before against after (108/255 over 9,676; 44/255 over 3,363) is within that. All are in the
session's scratchpad, `water7/final/before` and `water7/final/after`, for a person to look at.

**Review** (2026-12-17). Each finding of the review, and what was done:

1. *Go Simulator ignored a file's water.* `bridge.LoadScene` loads with `waterfile.NewReader()`
   for both commands, and the simulator sets `Options.Blocked` from the sea
   (`keepOutOfTheSea`). Tests: `a loaded scene keeps the sea its file describes`, `the walker
   cannot walk into the scene's sea`. Committed on Go Simulator's `dev` as `ec6d17f`, not pushed.
   `migrate-v0.5.sh` renames the package only; it now says why it cannot add the reader.
2. *Shading programs and data textures leaked until Release.* OpenGL and GLES free them a frame
   after the collector frees their shading or data texture (`handles.ReleaseWhenCollected` and a
   released queue, as meshes). OpenGL fills a changed data texture into the same name, so the
   name its cleanup releases stays its own. Test: `a shading that is no longer used has its
   program and data texture freed`, in both. The architecture guide says so.
3. *WebGL half floats.* HALF_FLOAT pixels reach WebGL as a Uint16Array. Test (js/wasm, in the
   CI's browser job): `half float pixels reach WebGL as a Uint16Array`.
4. *Metal and water.* `water/sources_metal_darwin_test.go` draws a sea, a river and a waterfall
   through Metal and checks each was drawn and has no `ShadingError`. It runs on the Mac only
   (listed in `macTests` of the CI rule); `darwin-check.sh` now type-checks `backend/metal` and
   `water` with their test files.
5. *`ShadingError` had no caller.* The viewer looks every 60 frames drawn and tells each failed
   shading once, in a notice with its name and reason. Test: `a shading that failed is told once
   in a notice`.
6. *Captures*: above.
7. *Migration page*: rows for `PassTimes.GroundDepth`, the profiler's pass name, the benchmark's
   line, `waterfile.invalid-tide` and `gles.SceneRenderer.Seconds`.
8. *The reader kept a failed file's rivers.* `gltf.Extension` has a `Begin`, called before each
   file; the water reader forgets there. Tests: `a reader that failed on one file gives the next
   its own shadings`, `an extension begins each file before its materials`.
9. *`MovesVertices` in the depth passes*: documented in `scene/shading.go` and the architecture
   guide; depth programs for moving vertices stay out of scope.
10. *Instanced followers.* `scene.Node.DrawnUnderCamera` is the one rule; the planner's checks,
    the ground depth casters, culling, the sort and `Bounds` ask it. Test: `an instanced node
    that says it follows the camera is drawn as any other`.
11. *The 3DS built the 256-cell grid to throw away.* `sample.IslandWith(sample.Settings{
    SeaGridDivisions: 32})` makes the island with the coarse sea; the 3DS programs use it. Test:
    `an island asked for a coarser sea never builds the finer grid` (by the bytes allocated).
12. *Metal's fog rule* follows the pipelines chosen: a shading that failed is fogged as the
    core's kinds. Test: `fog makes a surface opaque as the pipelines that draw it say`.
13. *Small items.* `planFor` lost its `world`; `Shading.Name`'s comment says what reads it;
    `viewpoint` speaks of no water and is in the rules test's core; a test ties every 3DS
    `.shbin`'s uniforms (its DVLE table) to its `.v.pica`'s declarations.

All checks pass after the fixes: `gofmt`, `go vet ./...`, `go test ./...` under `xvfb-run`, the
browser and 32-bit test runs, the reference generator, `platforms.sh`, `darwin-check.sh` (its
known `shader_check_darwin.go:68` line only) and `downstream.sh`. Still for a person: the Metal
test and the 3DS on their machines, and the five captures above.
