# 🎮 The 3DS's second screen, controls and memory

This page is for anyone writing a program for the Nintendo 3DS who wants an interface on the
bottom screen, the console's controls, and frames that stay short. How the top screen draws a
scene, and how to build, is in [on the Nintendo 3DS](8-3ds.md).

## The bottom screen

`nintendo3ds.FlatRenderer` paints a `draw2d.List` (an interface: Go UI's, or a program's own) on
the bottom screen, as `gles.FlatRenderer` does in browsers and on phones. `overlay` lays the list
out as rectangles of one atlas of glyphs, icons and rounded corners, and they are drawn in one
call.

On the PICA200 the atlas is a texture of one byte per pixel (A8), which has to be laid out in the
chip's own way. That is tiles of 8 × 8 pixels, from the bottom of the picture, Morton order inside
each tile (`platform/nintendo3ds/texture_encoding.go`, tested on any computer). A colour stage
then multiplies each rectangle's alpha by the atlas's coverage.

Pictures (`draw2d` images) are the overlay's second atlas, of straight RGBA pixels. It is tiled
the same way as an RGBA8 texture, whose bytes the chip reads as alpha, blue, green, red. Their
rectangles multiply the picture by their colour and then by the coverage, which rounds their
corners. Rectangles are drawn in runs, with or without a picture, in the list's order, so what is
painted over what stays the same. Both atlases have to stay within the chip's 1024 × 1024 pixels,
and a picture that changes uploads the whole pictures atlas again.

The chip has no fragment shader to read one picture sharp and another blended. So a sharp picture
(`draw2d.Image`'s `Sharp`, for pixel art) makes its whole list read the pictures atlas at the
nearest pixel: a game's top screen is sharp, the interface below stays smooth.

<p align="center">
  <img alt="The emulator's two screens: the village of the sample island above, in the morning; below, a dark blue Go UI panel titled Sample island with the tabs View, Light and Figures, Light chosen, a time of day slider at 10:00 and a fog switch, on" src="../images/3ds-interface.png" width="420">
  <img alt="The island from afar above; below, the View tab with a map of the island (a picture drawn by the program, coloured by height, with dots on the village and the peak) beside buttons to fly to the island, the village and the peak" src="../images/3ds-interface-map.png" width="420">
</p>

Both screens are drawn in one frame: `nintendo3ds.BeginFrame`, then `SceneRenderer.PaintStereo`
for the top screen and `FlatRenderer.Paint` for the bottom one, then `nintendo3ds.EndFrame`.
(`Draw` and `DrawStereo` begin and end a frame themselves, for a program with the top screen
only.) [Go for 3DS](https://github.com/akrck02/go-3ds) puts Go UI on the bottom screen this way.

## Both screens, and the controls

The API names the screens for what they are to any program, not for where the 3DS has them:

- the top one is the main `Screen` (`nintendo3ds.OpenScreen`);
- the bottom one is the `SecondScreen` (`OpenSecondScreen`, `SecondScreenWidth`);
- the 3D slider is the `DepthSlider`;
- the circle pad and the C-stick are a reading's `Stick` and `RightStick`.

The 3DS's own words stay in the comments, for whoever knows the console.

`nintendo3ds.Surface` is either screen. `SceneRenderer.PaintOn` and `FlatRenderer.PaintOn` draw a
scene or an interface on the top one or the bottom one. The bottom one has a depth buffer, so a
scene can be shown where it can be touched. Go UI's window for the 3DS uses it to swap the screens
with SELECT.

`nintendo3ds.ReadControls` reads the buttons, the circle pad and the touch screen.
`nintendo3ds.Controls` turns them into `input.State` (tested on any computer):

- the cross is the arrow keys, and L and R are minus and plus;
- A is Enter, and B is Escape and the system's back;
- the circle pad is the stick (`input.State.Stick`), and the touch screen the pointer.

The cameras read the stick as a game's player moves: the orbit and the map move their target over
the ground, the walk walks.

The C-stick (a New 3DS's) and the gyroscope are services of their own, started only when a game
asks. `nintendo3ds.StartMotionControls` starts both and says which did. From then on each reading
has `RightStick()` (the C-stick, from -1 to 1, as `Stick()` for the circle pad) and `Gyroscope`
(how fast the console turns, in degrees a second). `StopMotionControls` stops them, as the
gyroscope uses power.

`FlatRenderer` keeps the corners of every list it paints, one buffer per list painted in a frame.
A list that draws the same as the frame before (its fingerprint says so) is drawn again from
them, without being laid out: an interface that does not change costs the processor almost
nothing. Each rectangle is four corners and two triangles of a fixed index buffer, written
straight into linear memory.

`nintendo3ds.ReadMemory` tells how much of the console's memory is free: the linear memory the GPU
reads, the video memory and the application's region, which holds the Go heap. It is cheap enough
to read every second, for a program that shows its own resources.

## Memory and garbage

TinyGo's collector does not move what it keeps, so garbage made over and over fragments the heap
until a large block no longer fits. It also stops the program while it runs, so a frame should
make as little garbage as it can. `nintendo3ds`, the overlay and the scene planner make none in a
steady frame: their lists, bake and upload buffers are kept and filled again. A mesh no longer
drawn is let go, on the GPU and in the caches, 61 to 120 frames after it was last drawn (one to
two seconds at 60 frames a second). So a program that makes its scene again leaves nothing behind.
What a program builds every frame is the rest. tinygo-3ds's `NINTENDO3DS.md` lists what makes
garbage in TinyGo that would not in Go, and how to find it.

### Releasing a renderer

A renderer holds GPU memory for as long as it lives: its shaders, its textures, its meshes and
its lists' corners. A program that makes another renderer and goes on (a menu, then a game) calls
`Release` on the one it is done with, `SceneRenderer.Release` or `FlatRenderer.Release`, as on the
web and the desktop. It may be called anywhere in the frame loop: what it frees is let go of at
the next `BeginFrame`, in two steps.

- The 2D lights' render target goes first, outside the frame, as citro3d stops the console on one
  deleted inside a frame.
- The rest goes once `C3D_FrameBegin` has waited for the GPU to finish the frames that read it.
  Freed just after `EndFrame`, a texture could still be read by the GPU.

A released renderer must not draw again, and a second `Release` does nothing. The rectangles'
indices, made once and shared by every flat renderer, stay.

Nothing else deletes a render target inside a frame. The lights make theirs last, once their
textures are made, so lights with no room never leave one to delete in the middle of a `Paint`.
And `Screen.Close`, which deletes the screens' targets, comes after the last `EndFrame`.

Memory a renderer stops using in the middle of a frame waits too. It may be the atlas's or the
pictures' texture outgrown by a list, a scene texture whose picture changed, or a mesh baked again
under another light. A draw earlier in the same frame may still read it, as the GPU runs the frame
only after `EndFrame`. So it goes in the same queue as a released renderer, freed once the next
`BeginFrame` has waited.

A program that frees what it made itself, `Shader.Free` and `VertexBuffer.Free`, does the same by
hand. It frees between frames, once a `BeginFrame` after the last frame that drew with it has
waited, or when it ends. A second `Free` does nothing; using one after `Free` is not refused, and
reads memory that is gone. A test walks every path a program may call inside a frame, with Go's
own type checker, through `Free` and through functions kept in fields or locals. It fails on any
free not retired or not explained, so a new one cannot slip in unnoticed.

## Keeping a frame short

Measure before changing anything. Go UI's `go-ui/window.LastFrameTimes` splits a frame into
waiting for the GPU, painting the scene, what is drawn over it, the interface, and handing the
frame over. The processor's time to prepare an interface is not where it costs; laying it out as
rectangles is.

- **The overlay costs by the rectangle.** `FlatRenderer` lays a list out only when it draws
  something else than the frame before; an interface that stands still costs almost nothing. A
  part that changes every frame (a clock, an animation, figures read every second) makes its whole
  list be laid out again: keep it small, or update it seldom. Each list keeps its own layout,
  found by the list itself or by what it draws, so a frame that skips one list (a menu closed)
  leaves the others as they were.
- **Pixel-art shapes are many rectangles.** A window with an outline, a frame, rounded corners in
  steps and a shadow is fifteen or more; a key with a lip, twenty. They are cheap while they stand
  still and dear on the frames they change. A graph is two rectangles a column (the filled part
  and the track), not one a block.
- **The scene's own drawing goes in both eyes.** With 3D on, the scene's `Overlay.Drawing` is
  painted twice: keep it to a sight and a label.
- **Waiting for the GPU** is the time the PICA200 took for the frame before: triangles, filled
  pixels and blending. Fewer triangles far away, and fewer layers of transparent rectangles,
  lower it.
- **The New 3DS's fast mode** is on: `nintendo3ds.OpenScreen` asks for it (804 MHz and the
  second-level cache; libctru leaves the processor at 268 MHz otherwise).

## Warnings on the console

A frame works around some problems: the overlay's images full at the GPU's largest texture, no
room for the 2D lights, or no room for a 2D list or its pictures, which are then not painted.
Each is written as a `warning:` line on the console, once, starting with its code
(`overlay.atlas-full`, `nintendo3ds.lights-unlit`, `nintendo3ds.flat-unpainted`). The codes are in
[troubleshooting](../7-troubleshooting/4-drivers-and-other-platforms.md), so they can be searched
for. Elsewhere the warning goes to the program's `log/slog` logger. On the 3DS that package alone
would add about 42 KB to every `.3dsx`, so the overlay leaves it out there.
