# ⚡ Performance

This page is for someone who wants to know what makes a large scene fast, and how it was
measured. It records a plan that is now done: three phases took a 60–90 km island from about
25 to over 200 frames a second.

Measured with `go run ./cmd/visor -benchmark 120 scene.glb` (GPU timer queries per pass, averages
after a warm-up) on an Apple M4, 2560×1600 framebuffer. Test scene: a 60–90 km island exported by
a procedural scene generator (terrain, towns, rivers, 87,069 instanced trees, floating islands).

## Baseline

| View | CPU | GPU shadows | GPU sky | GPU scene | GPU total |
|---|---|---|---|---|---|
| Overview (default orbit) | 20.6 ms | 19.0 ms | 1.1 ms | 20.3 ms | 40.4 ms |
| Close (orbit zoomed in) | 22.1 ms | 20.9 ms | 1.1 ms | 20.4 ms | 42.4 ms |
| Walking (`-walk`) | 21.0 ms | 19.8 ms | 1.5 ms | 19.5 ms | 40.8 ms |
| Overview, `-no-shadows` | 2.6 ms | — | 1.5 ms | 20.4 ms | 21.9 ms |

* Every frame draws **17.5 million triangles** in 16 draw calls, and the same again in the shadow pass.
* **Trees are 94 % of them** (16.5 M): 87,069 instances of meshes with 27–260 triangles, drawn
  whole whether they are visible, far away or behind the camera. The terrain is 0.63 M, the sky
  islands 0.21 M, the rest below 0.1 M.
* The cost does not change at 640×400: the renderer is **bound by geometry, not by pixels**.
* With shadows the CPU time jumps from 2.6 to ~21 ms. The driver stalls on the second full-scene
  pass (and the profiler waits for the GPU), so CPU time follows the GPU work.
* Loading takes 55–140 ms and the first frame 25–90 ms (uploads): not a problem today.
* The ground depth map (how deep the sea is, for the `water` package) costs nothing after the first frame (rendered
  once); the sky is ~1 ms at full resolution.

Result: ~25 fps with shadows, ~45 fps without, in every view.

## Target

60 fps with shadows in every view at 2560×1600 on this machine: **GPU total under 12 ms**, leaving
room for simulations. Every step below was measured with `-benchmark` on the views of the
baseline table; the rows are in the results.

## Phase 1: draw only the trees that matter
* `scene.Mesh.Details` holds simpler versions with the apparent size (fraction of the screen
  height) below which each one is used; glTF mesh extras `"detail": [{"mesh", "screenSize"}]`.
* Every instanced node is sorted into a grid of cells (about 64 instances each). Each pass (main
  and shadows) keeps the cells inside its frustum. It chooses a level per cell from the apparent
  size of its largest instance at its nearest point, and draws one call per level. Instance buffers are
  uploaded again only when the chosen cells change. Single meshes are culled by their box and use
  their levels too.
* The shadow pass culls against the light's frustum and uses the same level as the main pass: one
  level coarser made tree shadows visibly angular in close views.
* The scene's exporter writes two simpler trees: fewer faces (below 3 % of the screen height) and, far away,
  an 8-face crown with a 3-sided trunk (below 0.8 %). Without the trunk the far forest looked
  lighter than before, so it stays.
* Keeping the shadow map between frames was left out: plants bending in the wind change the
  shadows every frame, so it would rarely apply.

## Phase 2: a steady frame time
* **Steady measurements first.** With vsync the GPU idles between frames and lowers its speed,
  so the same configuration measured 10–16 ms. Benchmarks now disable vsync and add a second
  round without timer queries; its time between frames is the figure to compare (below).
* **Terrain in chunks**, done in the exporter, since the renderer already culls single
  meshes by their box and picks their levels. The scene's exporter cuts the height grid into
  64×64-cell chunks. Each has versions keeping one vertex in 2, 4 and 8 (used below 34 %, 17 % and
  8.5 % of the screen height). Each also has skirts under the edges, deep enough for the largest
  difference between a full and a coarsest edge. So neighbours of different detail leave no
  cracks. A generic quadtree in the renderer was not needed.
* **Partial uploads**: `Instances.MarkChanged(indices...)` updates only those instances
  in the grid (their cell box grows if they move away) and rewrites only their slot in each batch
  holding them (`glBufferSubData`). Updating 1,000 of 87,000 instances costs 1.3 ms on the
  processor against 20.3 ms to prepare the grid again (plus a full upload). `Dirty`
  prepares everything again, as a change in the number of instances does by itself.
* **Processor side**: without timers it takes 0.7–1.4 ms per frame, so caching the
  command list is not worth it yet.
* **Sky**: instead of a lower resolution (stars are one pixel wide), the sky is drawn
  after the opaque scene with the depth test. So covered pixels cost nothing: 1.1 → 0.2 ms in the
  overview, 1.5 → 0.6 ms walking. Transparent things (water, waterfalls) are drawn after it.

## Phase 3: size and loading

* **Smaller files.** The exporter's glTF writer quantizes (`KHR_mesh_quantization`). Colors take
   one byte per channel, normals one byte per component, and indices 16 bits when they fit.
   Positions are 16-bit integers, with the center and the scale in the node. Instance rotations and
   colors are integers too. Meshes that are instanced keep float positions, as the node scale would
   distort every instance. The levels of a terrain chunk share its box, since they are drawn with
   the same node. The island goes from **76 MB to 33 MB** (19 → 10 MB zipped for sharing).
   * Two fixes came with it. The renderer transformed normals with the model matrix itself,
     wrong for scales that differ per axis; it now uses the inverse transpose (no measurable
     cost). And with quantized positions the writer must store normals in the mesh's own
     coordinates (world normals multiplied by the node scale, normalized). With world normals the
     terrain looked flatter. After both, renders differ from the float file by under one colour
     level on average.
   * Speed does not change (the loader expands to floats) and loading goes from ~60–100 ms to
     ~60 ms.
   * `EXT_meshopt_compression` was left out: it needs a decoder in Go and would save a few more
     megabytes on a file that zips to 10 MB.
* **Background loading** was not needed: the scene loads in about 60 ms and uploads in about
   80 ms. It becomes worth it for scenes several times larger.

## Small devices: nothing allocated per frame

A phone, a browser tab and the 3DS have little memory, and Go's collector runs when allocations
add up. A frame that allocates a little makes a pause every few seconds, which shows as a stutter.
So what runs every frame or every key allocates nothing once its buffers have grown. That is the
frame loop's clock, the input state, the 3DS's baking and layouts, Android's and the browser's
frames and keys, and a headset's frame. A test beside each measures it with `testing.AllocsPerRun`, so a
regression fails.

Two allocations were hard to see because Go made them, not the code. Handing C the address of a
Go variable moves the variable to the heap at every call (`go build -gcflags=-m` shows it). So
Android passes small values by value, and the headset's calls are marked `#cgo noescape`. And
in a browser, every string read from a JavaScript event costs a couple of allocations in
`syscall/js` itself: those are measured and bounded, not removed.

## Out of scope for now

* GPU-driven culling with compute shaders: macOS stops at OpenGL 4.1, which has no compute
  shaders. It would come with a Vulkan or Metal backend.
* Changing the look (fewer trees, lower shadow resolution): the goal is the same image, faster.

## Results

<p align="center">
  <img alt="GPU time per frame with shadows, in milliseconds: overview 40.4 at the baseline and 12.3 after phase 1; close 42.4 and 8.9; walking 40.8 and 10.7" src="../images/optimization-results.svg" width="880">
</p>

| Step | View | CPU | GPU shadows | GPU scene | GPU total |
|---|---|---|---|---|---|
| Baseline | Overview | 20.6 ms | 19.0 ms | 20.3 ms | 40.4 ms |
| Baseline | Close | 22.1 ms | 20.9 ms | 20.4 ms | 42.4 ms |
| Baseline | Walking | 21.0 ms | 19.8 ms | 19.5 ms | 40.8 ms |
| Phase 1 | Overview | 8.5 ms | 3.7 ms | 6.5 ms | 12.3 ms (10.1 in another run) |
| Phase 1 | Close | 8.6 ms | 4.3 ms | 2.7 ms | 8.9 ms |
| Phase 1 | Walking | 9.2 ms | 2.9 ms | 4.3 ms | 10.7 ms |
| Phase 1 | Overview, no shadows | 5.0 ms | — | 8.1 ms | 10.7 ms |

Triangles per frame after phase 1: 2.7 M in the overview (was 17.5 M), 1.0 M close, 1.6 M
walking; shadows 1.1–2.4 M (was 17.5 M). Runs vary by about 2 ms; CPU times include waiting for
the GPU timers.

From phase 2 on, measured without vsync; the figure is the time between frames in the round
without timers (the steadiest), with the processor time of that round.

| Step | View | Processor | Time between frames |
|---|---|---|---|
| Phase 1 | Overview | — | 5.54 ms |
| Phase 1 | Close | — | 3.81 ms |
| Phase 1 | Walking | — | 3.24 ms |
| Phase 2 | Overview | 1.35 ms | 4.73 ms (~210 fps) |
| Phase 2 | Close | 0.87 ms | 3.13 ms (~320 fps) |
| Phase 2 | Walking | 0.65 ms | 2.46 ms (~400 fps) |
| Phase 3 | Overview | — | 4.81 ms (same as phase 2) |
| Phase 3 | Walking | — | 2.47 ms (same as phase 2) |

Triangles after phase 2: 2.2 M in the overview, 0.46 M close, 1.15 M walking.

Phase 3 changed the file size, not the speed: 76 → 33 MB, loading ~60 ms.

---

[← All the documentation](../1-overview.md)
