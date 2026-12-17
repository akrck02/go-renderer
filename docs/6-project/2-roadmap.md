# 🗺️ Roadmap

Where Go Renderer stands, what is planned next, and what is still undecided. Plans are the
author's: what he has not decided is written as a question, not as a promise. The latest release
is v0.4.0; what landed since is on `main` without a version yet.

## Done

The first prototype's goals are reached: local, world and viewport coordinates; 2D and 3D drawn in
world and in viewport space; a moving camera; input bindings. Beyond them:

| Where it draws | Through | State |
|---|---|---|
| Linux, Windows, macOS | OpenGL 4.1 (`opengl`) | the full scene renderer, the overlay and 2D |
| macOS | Metal (`metal`) | the scene renderer and the overlay, the default on a Mac; see [Metal](../4-guides/7-metal.md) |
| A web page | WebGL2 (`browser`, `gles`) | the overlay, 2D and a simpler scene; see [in a web browser](../4-guides/5-web.md) |
| Android, and headsets | OpenGL ES (`android`, `gles`; the session is Go for Meta Quest's `openxr`) | as the browser; see [on Android](../4-guides/6-android.md) and [headsets](../4-guides/14-headsets.md) |
| The Nintendo 3DS | citro3d (`nintendo3ds`) | scenes, textures, the overlay and the controls; see [on the Nintendo 3DS](../4-guides/8-3ds.md) |

The renderers for browsers, phones and the 3DS fit what they upload to what the device takes, and
say so once ([when the device is small](../4-guides/15-when-the-device-is-small.md)). Every error,
and every problem a frame reports, carries a code.

Water lives outside the core since [proposal 7](../proposals/7-water-outside-the-core.md)
([its result](../proposals/7-water-outside-the-core-result.md)). Packages `water` and
`water/waterfile` hold the sea, rivers, waterfalls and their glTF extras, on the core's shading
hooks. The scene knows nothing of water, and a frame with water costs no more than before.

## Next: towards 1.0

The plan is [proposal 1, towards version 1.0](../proposals/1-towards-version-1.md), approved by
the author. Its aim is trust, not new features: a 1.0 that promises every package stays stable.

- **Done:** the CI, the `failure` package and codes for every error, and the baseline
  benchmarks. The CI runs format, vet and tests on the desktop, as WebAssembly and on a 32-bit
  processor. It vets for Android, builds the 3DS programs, and checks their shaders against their
  sources. Also done: the [audit](../proposals/1-audit.md) of every package and its phases A to D,
  which await the author's review.
- **Done, and checked by tests:** the structure, and a code on every problem a frame reports.
  Packages import down the floors, none holds more than 25 files nor a file more than 400 lines,
  and what runs every frame allocates nothing. The rules and the test that checks each are in
  [contributing](../8-contributing.md).
- **Open:**
  - frames of the sample island drawn under Mesa in CI and compared with reference pictures (the
    tests that draw already run in CI, under Xvfb with Mesa's software driver);
  - Metal on a real Mac before each release. Its renderers already use shared storage; only
    reading a frame back on an Intel Mac still uses the deprecated managed storage;
  - the page that says what 1.0 promises, and the README's status;
  - the author's review of every AI-written part, and the AI disclosure updated after it;
  - whole-word names: its test is still skipped, as short names (`u`, `v`, `id`, `config` and
    others, `android`'s `GL`, `Config` and `ID` among them) are still declared.

## Known gaps

Smaller things that are true today and not yet planned; the details are under each guide's *Not
yet*, gathered in the [overview](../1-overview.md#-not-done-yet).

- Metal does not fit pictures and meshes to a small device yet.
- The browser and Android draw a simpler scene than the desktop: no shadows, sky dome or waves.
- No true instanced drawing in WebGL2 and OpenGL ES: a forest costs a copy of each mesh.

## Open questions

- **Vulkan, WebGPU and the software painter.** They are stubs that return
  `<backend>.not-implemented`, and the author decided they stay, to be built later. When, and in
  which order, is not decided. An earlier version of this page put them in a 2.0.
- **Android and the 3DS in CI.** Go Renderer's workflow has an `android` job (vet with the
  runner's NDK) and a `nintendo3ds` job (the 3DS programs built with the author's TinyGo). Running
  their tests on a device or an emulator is still open; go-engine's
  [proposal 14](https://github.com/akrck02/go-engine/blob/main/docs/proposals/14-stable-releases.md)
  covers its own.
- **When v0.5.0 comes.** The work since v0.4.0 is to be released as v0.5.0, with
  [its migration page](3-moving-to-v0.5.md); its date is not decided.

---

[← All the documentation](../1-overview.md)
