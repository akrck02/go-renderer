<p align="center"><img alt="" src="images/logo.svg" width="120"></p>

# Welcome to Go Renderer 👋

**Go Renderer draws pictures with a computer's graphics card**: 3D scenes of islands, towns, forests, the sea and the sky, by day and by night, and the flat buttons and panels other programs put over them. It is written in Go, to learn how 3D graphics work from the inside.

<p align="center"><img alt="An island with a lighthouse among trees, a label over it and a few cards of text on screen" src="images/tutorial/tutorial-4.jpg" width="720"></p>

You describe what is in the scene (*a hill here, a tower there, the sun this high*) and Go Renderer draws it whenever something changes, as you fly round it, walk on it or look at it as a map. It can also open whole scenes made by other tools, in the glTF format.

## Is it for me?

- ✅ You want to **look** at a 3D scene: open one with the viewer, no code needed.
- ✅ You are **learning** how 3D graphics work: triangles, light, cameras.
- ✅ You write Go and want to **show** a scene, a map or a simulation.
- ❌ You need a finished game engine or a product to ship: this is an experiment.

## Where to start

Pick the line that sounds like you.

| If you… | Read | Time |
|---|---|---|
| just want to **see** what it does | [Try it without writing code](#try-it-without-writing-code) | 2 min |
| are **new** to it and want to install it | [Get started](2-get-started.md) | 15 min |
| want to **learn** step by step | 🏴‍☠️ [The quest](3-the-quest/0-the-quest.md): an island with a lighthouse, in 6 levels | 90 min |
| want to know **how one part works** | [The guides](4-guides/1-architecture.md): the viewer, labels, glTF, web, Android | — |
| are **looking up** a type or a function | [The reference](5-reference/0-packages.md) | — |

## Try it without writing code

With Go installed and the project copied (see [Get started](2-get-started.md)), one command opens a made-up island to fly round:

```sh
go run ./cmd/visor -sample island
```

Drag to turn, scroll to come closer, **Tab** to walk, **M** for a map and **N** for the night. Any `.glb` file opens the same way: `go run ./cmd/visor scene.glb`.

## ✨ What it looks like

<table>
<tr>
<th width="33%">Walking on the ground</th>
<th width="33%">A map without perspective</th>
<th width="33%">The sun at any hour</th>
</tr>
<tr>
<td>
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/walk-dark.png">
  <img alt="Standing in the square in front of the harbour house, under clouds by day or stars at night" src="images/walk-light.png">
</picture>
</td>
<td><img alt="The whole island from straight above: the forest, the bare summit, the river and the village" src="images/map.png"></td>
<td><img alt="The island at dusk, with long shadows and the sky fading towards the horizon" src="images/dusk.png"></td>
</tr>
<tr>
<td>Eye height, the sky with clouds, the moon and the stars; labels follow what they name.</td>
<td>From straight above or at the isometric angle, so lengths can be compared anywhere.</td>
<td>Shadows from the sun, fog, a sea that fades into the shore, and night under the moon.</td>
</tr>
<tr>
<td colspan="3" align="center">All of it is the built-in, made-up sample island (<code>-sample island</code>), captured with <code>cmd/visor -capture</code>.</td>
</tr>
</table>

## 🔍 How it works

<p align="center">
  <img alt="A scene, from a glTF file or built in Go → scene and sceneplan decide what a frame draws, with no graphics calls → it is drawn through OpenGL in a desktop window, through Metal on a Mac, or through OpenGL ES in a web page or on a phone" src="images/how-it-works.svg" width="880">
</p>

What a frame draws (culling, levels of detail, instance batches, shadows, sky, water, the overlay)
is decided once, in plain Go; each backend only uploads and draws that plan. Next to it sits the
original, hand-written immediate-mode contract, where a program says "draw this triangle" every
frame. [More on the architecture →](4-guides/1-architecture.md)

## 🎯 Goals

* **Understand the pipeline:** vertex processing, clipping, rasterization and fragment shading.
* **Clean abstraction:** an idiomatic Go API that hides backend complexity from the application.
* **Minimal dependencies:** core maths and rendering concepts built by hand, to understand them.

## All the pages, in reading order

The menu on the left (or the files in `docs/`) follows this order.

**Start**

- [Overview](1-overview.md): this page
- [Get started](2-get-started.md): install, the sample island, your first scene

**Learn**

- [The quest](3-the-quest/0-the-quest.md): six levels that build an island with a lighthouse

**Guides: how each part works**

- [Architecture](4-guides/1-architecture.md)
- [The loop, the scene and input](4-guides/20-the-loop-the-scene-and-input.md): the immediate-mode loop, the retained scene, loading, input and cameras
- [The viewer](4-guides/2-viewer.md): every key and option
- [The overlay](4-guides/3-overlay.md): labels, header, notices
- [Drawing over the view](4-guides/19-drawing-over-the-view.md): free drawing, pictures, frosted glass, 2D lights
- [glTF extras](4-guides/4-gltf-extras.md)
- [In a web browser](4-guides/5-web.md)
- [The canvas as a window](4-guides/18-the-canvas-as-a-window.md): size, input, the loop and a lost context in a page
- [On Android](4-guides/6-android.md)
- [Metal](4-guides/7-metal.md)
- [On the Nintendo 3DS](4-guides/8-3ds.md)
- [The 3DS's second screen, controls and memory](4-guides/21-3ds-screens-controls-and-memory.md)
- [Drawing in 2D](4-guides/9-drawing-in-2d.md): shapes, text, images, paths and strokes
- [Scenes in areas of the window](4-guides/10-scenes-in-areas.md): two views, a radar
- [Reading pads and keys, and filling the screen](4-guides/11-pads-keys-and-the-whole-screen.md)
- [Textures on meshes](4-guides/12-textures-on-meshes.md): built-in textures, pictures of your own, glTF
- [Drawing an SVG icon](4-guides/13-svg-icons.md): reading icon sets, and how a path becomes pixels
- [Drawing for a headset](4-guides/14-headsets.md): OpenXR on Android, each eye's picture, the controllers
- [When the device is small](4-guides/15-when-the-device-is-small.md): what is shrunk, split and said when a GPU takes less
- [Typing and pointing on Android](4-guides/16-android-text-and-access.md): the keyboard's text, mice, touchpads and pens
- [Notifications, access and files on Android](4-guides/22-android-notifications-access-and-files.md): notifications, the phone's services, TalkBack, emoji, choosing files
- [Text and fonts](4-guides/17-text-and-fonts.md): which fonts draw, other scripts, emoji, icons, smaller builds

**Reference**

- [Packages](5-reference/0-packages.md): every type and function

**When something goes wrong**

- [Troubleshooting](7-troubleshooting/1-building-and-opening-a-window.md): the errors people meet, and the fix, in four pages:
  [building and opening a window](7-troubleshooting/1-building-and-opening-a-window.md),
  [messages while it runs](7-troubleshooting/2-messages-while-it-runs.md),
  [files a program reads](7-troubleshooting/3-files-a-program-reads.md) and
  [drivers and other platforms](7-troubleshooting/4-drivers-and-other-platforms.md)

**The project**

- [Contributing](8-contributing.md): the code's layout, building, testing, proposing a change
- [Performance](6-project/1-performance.md): what makes a large scene fast, measured
- [Roadmap](6-project/2-roadmap.md)
- [Moving to v0.5.0](6-project/3-moving-to-v0.5.md): the new import paths and names, and a recipe that rewrites a program
- [Towards version 1.0](proposals/1-towards-version-1.md): the proposal for a stable release

## Words you will meet

| Word | What it means |
|---|---|
| Go | A programming language. To try these projects you install it once, from go.dev, and type `go run …` in a terminal. |
| Terminal | The window where you type commands: *Terminal* on macOS and Linux, *PowerShell* on Windows. |
| Repository | A project's folder of files, kept on GitHub. `git clone <address>` copies it to your computer. |
| Scene | Everything a 3D picture holds: ground, houses, trees, the sea, the sky and the sun. |
| `.glb` file | A 3D scene in one file, in the open glTF format: many programs (Blender among them) open and write it. |
| Quest | The tutorial of these docs: short levels, each ending with something that works and an achievement. |

## 🚧 Not done yet

- **In a browser:** the full scene renderer in WebGL2 (shadows, the sky dome with stars and clouds,
  waves and tides, wind and snow), loading `.glb` files in the page, the on-screen
  keyboard and the system clipboard at any time, WebGPU, and smaller
  files with TinyGo. See [in a web browser](4-guides/5-web.md#not-yet).
- **On Android:** keyboards for Chinese and Japanese (not tried yet), long presses, and the full
  scene renderer (shadows, sky, waves) on phones. See [on Android](4-guides/6-android.md#not-yet).
- **Browsers and phones both:** true instanced drawing (WebGL2, OpenGL ES 3), so very large
  forests do not cost a copy of each mesh.
- **On the Nintendo 3DS:** textures tried on the console itself (only in the emulator so far),
  how fast the scene is there, and loading scenes from the SD card. See
  [on the Nintendo 3DS](4-guides/8-3ds.md#not-yet).
- **Metal:** a look on screen at live resizing and at a second screen with another scale; sky
  images and simulations that move instances every frame are not tested yet. See [Metal](4-guides/7-metal.md).
- **The immediate-mode contract:** OpenGL is its only complete backend; the others are the goals of
  the [roadmap](6-project/2-roadmap.md).

## The family

Go Renderer is one of a family of small projects that work together:

| Project | What it does |
|---|---|
| **Go Renderer** (this one) | draws 3D scenes and flat interfaces |
| [Go UI](https://github.com/akrck02/go-ui) | buttons, panels and whole applications |
| [Go UI for Android](https://github.com/akrck02/go-ui-android) | Android apps that look like Android's own |
| [Go Sound](https://github.com/akrck02/go-sound) | sound and music |
| [Go Scene Builder](https://github.com/akrck02/go-scene-builder) | 3D scenes from a flat map |
| [Go Simulator](https://github.com/akrck02/go-simulator) | simulations (moving things, weather, growing towns) that change the scene while the viewer shows it |
| [Go Terrain Simulator](https://github.com/akrck02/go-simulator-terrain) | ground shaped by rivers |
| [Go Climate Simulator](https://github.com/akrck02/go-simulator-climate) | weather and biomes |
| [Go Flora Simulator](https://github.com/akrck02/go-simulator-flora) | forests that grow |
| [Go Urban Simulator](https://github.com/akrck02/go-simulator-urban) | towns that grow |
| [Go Motion Simulator](https://github.com/akrck02/go-simulator-motion) | a scene that moves |
| [Go for 3DS](https://github.com/akrck02/go-3ds) | Go on the Nintendo 3DS |

> ⚠️ All of them are **educational experiments**, written with an AI assistant and pending review by their author: good for learning and playing, not for production.
