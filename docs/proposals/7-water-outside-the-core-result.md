# 7. Water outside the core: result

> The Result of [proposal 7](7-water-outside-the-core.md): what it measured, built and reviewed.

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

---

[← Proposal 7](7-water-outside-the-core.md)
