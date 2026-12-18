# 🖌️ Drawing over the view: `Overlay.Drawing`

Labels, the header and notices are laid out by the renderer ([the overlay](3-overlay.md)). For
anything else drawn over the view (panels, buttons, a status bar), a program fills a **draw list**
of package `draw2d` every frame. It sets `world.Overlay.Drawing` to it once. It is painted last, over the labels.

```go
var drawing draw2d.List
world.Overlay.Drawing = &drawing

// in the update function, every step:
drawing.Reset()
card := draw2d.Rectangle{X: 24, Y: 24, Width: 220, Height: 64}
drawing.Shadow(card, 10, 10, 3, draw2d.MustHex("#14202f2e"))
drawing.Rectangle(card, 10, draw2d.MustHex("#ffffff"), draw2d.MustHex("#dde3ea"), 1)
drawing.Icon("lightbulb", 40, 48, 16, draw2d.MustHex("#4a5768"))
drawing.Text("The lamp is lit", 64, 61, 13, draw2d.Regular, draw2d.MustHex("#14202f"))
```

| Command | What it draws |
|---|---|
| `Rectangle(area, radius, fill, border, width)` | A rectangle with rounded corners, a fill and a border inside its area |
| `Shadow(area, radius, blur, drop, colour)` | A soft shadow for a rectangle, fading out over `blur` pixels and falling `drop` pixels |
| `Text(text, x, baseline, size, weight, colour)` | One line of text: `Regular`, `Medium`, `Bold` or `Mono` |
| `Icon(name, x, y, size, colour)` | A Lucide icon in a square |
| `Image(picture, area, radius, tint)` | A picture covering a rounded rectangle, cropped evenly where their shapes differ; white tints nothing |
| `PushClip(area)` / `PopClip()` | Cuts what follows to a rectangle (nested clips intersect) |
| `SetLayer(layer)` | Higher layers cover lower ones, whatever order they were added in |

Commands wholly outside the current clip are left out as they are added. So the rows of a long
scrolled list out of sight cost nothing to paint. A text goes when its line misses the clip above
or below, or starts past its right edge. `Fingerprint(seed)` sums up a list in one number. A window
that draws on demand compares it with the last frame's, to skip a frame that would look the same.
`PlainFingerprint()` is the same sum without a seed. It allocates nothing, so the 3DS works it out
for every list, every frame.

Coordinates are **layout pixels** from the top-left corner, the same units as the cursor in
`input.State`. On a high-density screen the renderer doubles them. So sizes match on every screen,
and text is drawn at its real pixel size. Shapes use the same atlas as the labels (the disc, ring
and shadow pictures, cut into nine pieces). Clipping is done on the processor: each rectangle is
cut, and its atlas coordinates with it.

To lay text out before drawing it, `overlay.NewMeasurer(overlay.Fonts{})` measures a line exactly
as it will be painted (`MeasureText(text, size, weight, scale)`). It needs no graphics context. Every command, with paths and strokes, is in [drawing in 2D](9-drawing-in-2d.md). Interface
libraries such as [Go UI](https://github.com/akrck02/go-ui) build on these two pieces.

## Pictures

A picture is a `draw2d.Image`. `draw2d.DecodeImage(reader)` reads a PNG, JPEG or GIF (a file the
program embeds). It refuses one that declares more than 16,384 × 16,384 pixels
(`draw2d.picture-too-large`), before making its pixels. `draw2d.NewImage(picture)` takes an
`image.Image`, and `draw2d.NewBlankImage` makes one whose pixels the program writes itself. Keep it
between frames: its pixels are uploaded once. To show other pixels in it (a video's next frame),
write them into `Pixels` and call `Changed`. Only its own area is uploaded again. Pixel art sets
`Sharp`: scaled up, its pixels stay square blocks instead of blending into their neighbours. The
shaders read such a picture at the middle of its nearest pixel. The quads say so by adding a large
offset to their picture position (`SharpPictureOffset`, in the module's `internal/shading`). So
every other picture is read smoothly, and the vertices keep their layout.

Pictures sit side by side in a second atlas, of colours (`overlay.Pictures`, RGBA, made with the
first picture). A picture's quads read their colours there and their coverage in the grey atlas,
as any rounded rectangle does, so corners and clips work as for every other shape. Photos larger than 2048 pixels are scaled down to it as they are
copied in. The atlas grows to 4096 pixels. When even that is full, it is emptied and holds only
the pictures of the frame being drawn. On a device whose largest texture is smaller, both atlases
stop there. What still finds no room is not drawn, and `overlay.atlas-full` says so once (see
[when the device is small](15-when-the-device-is-small.md)).

A program that is only an interface, with no scene, uses `opengl.FlatRenderer`: it clears the
window to a background colour and paints a draw list, with the same atlases.

The last step, from quads to pixels, is written once, in `gles`, for OpenGL ES. The desktop's
OpenGL draws it too: `opengl` hands gles a small translator (`desktopFunctions`). It turns each
OpenGL ES call into its OpenGL 4.1 one, and rewrites the shaders' GLSL ES 1.00 into GLSL 4.10 as
they are compiled. It also keeps the vertex array object a desktop context needs and OpenGL ES 2
has not. Going through an interface costs nothing that can be measured. A call through it takes
the same 22.7 ns as a direct one, and a frame makes 28 of them (61 with eight lights).

## Frosted glass: backdrops

A translucent panel over a busy picture reads better when what is behind it is blurred, as frosted
glass. `Backdrop` asks for that, just before the panel's own rectangle:

```go
panel := draw2d.Rectangle{X: 24, Y: 24, Width: 280, Height: 160}
drawing.Backdrop(panel, 12, 24)                                        // blur what is behind by 24 pixels
drawing.Rectangle(panel, 12, draw2d.MustHex("#ffffff10"), draw2d.Transparent, 0) // the pane over it
```

The panel's area now shows the frame behind it, blurred, with the pane's faint white on top.

**How it is drawn.** The painter does not blur anything itself. It marks the backdrop's quads, and
before the first backdrop of each layer it asks the backend for a **snapshot**
(`Painter.Snapshots`). The backend stops drawing there, copies the frame so far, shrinks it to half
a few times and blurs the smallest copy in two passes, across and down. Then it goes on drawing,
and every backdrop of that layer reads the blurred copy where it sits on screen.

**What it costs**, and how that is kept small:

- **Nothing, without backdrops.** A list with none is still one draw call, with one more value per
  vertex.
- **One blur per layer, not per panel.** Ten panels of one layer share a snapshot. The price is
  that a panel does not blur another panel of its own layer; a dialog, on a layer above, blurs the
  panels under it.
- **The blur runs on a small picture.** For a 24-pixel blur the copy is halved four times, to a
  sixteenth of the screen's side. So the blur itself works on under half a percent of the pixels.
  Halving is a cheap, smooth average of four pixels into one. What is left is moving the frame
  once. It is copied into a texture first, then halved, as OpenGL ES 2 cannot copy and shrink at
  once. The desktop's OpenGL draws the same code.
- **The textures are kept.** They are made the first time and again only when the window changes
  size.
- **Metal** reads the drawable directly, which needs the layer's `framebufferOnly` off on every
  frame: a small cost of its own, frosted or not.

Measured with OpenGL drawn by the processor (llvmpipe, no graphics card: the slowest case), a
frame of ten frosted panels over stripes, against the same frame without backdrops:

| Window | Without backdrops | With backdrops |
|---|---|---|
| 1280 × 760 | 3.1 ms | 5.1 ms |
| 2560 × 1520 | 7.0 ms | 13.5 ms |

A graphics card does the same work in a fraction of that. An interface that draws only when
something changes, as Go UI's window does, pays it only on the frames it draws. Over a 3D scene,
which draws every frame, it is paid every frame. A blur of 0 asks for no backdrop at all, so a
system that asks for less transparency costs nothing.

Not done yet:

- Metal blurs a flat interface's backdrops, but not those over a 3D scene. It leaves those out
  (the panels show unblurred).
- A multisampled OpenGL window cannot be copied that way (no program of the stack asks for one).
- The snapshot is the whole frame. Copying only the area under the panels would save more on
  large windows.
- In gles, a frame wider or taller than the device's largest texture leaves its backdrops
  unblurred, said once as `gles.backdrop-unblurred`.

## Light: 2D lights

A 2D game looks flat until something is lit: a lamp's warm circle in a dark room, a sign that
glows. Painting a halo over the picture cannot do it, because light also has to *darken* what it
does not reach. So lights work the way Unity's 2D lights do. They are added together into a
**picture of light**, which starts at an ambient colour. Then the frame is **multiplied** by it.

```go
white := draw2d.Color{1, 1, 1, 1}
drawing.Image(room, draw2d.Rectangle{Width: 400, Height: 240}, 0, white)        // what is lit
drawing.PointLight(200, 120, 20, 80, draw2d.MustHex("#ffeeaa"))                // full within 20 px, gone at 80
drawing.SpriteLight(signGlow, draw2d.Rectangle{X: 40, Y: 30, Width: 64, Height: 32}, white)
drawing.Lighting(draw2d.Color{0.6, 0.6, 0.8, 0.7})                         // the ambient: a dim blue
drawing.Text("Score 10", 8, 20, 16, draw2d.Medium, white)                  // after it: unlit
```

`Lighting` lights everything drawn before it, with the lights added since the last `Lighting`.
What comes after it, such as the interface, keeps its own colours. Inside a clip (`PushClip`) it
lights only the clip: a game's view lit inside an editor leaves the panels around it as they are. A colour's alpha is its
**intensity**: an ambient of `{1, 1, 1, 1}` leaves everything as it is, and an alpha of 0.5 halves it.

**Light can brighten too.** Light is kept at half: 0.5 in the picture of light leaves a colour as
it is, and 1 makes it twice as bright. The multiply counts the light twice (it blends the frame by
the light *and* the light by the frame). So a lamp in daylight still shows, up to twice the
brightness, with no extra cost.

**How it is drawn.** As with backdrops, the painter only marks where each `Lighting` falls
(`Painter.Lightings`), and lays the lights out apart from the other quads (`Painter.Lights`). At
each lighting the backend:

1. clears a picture of light, at half the screen's resolution, to the ambient;
2. adds the lights into it, one square each. A point light's shader fades it smoothly from its
   inner radius to its outer one, and a sprite light shines through its picture;
3. draws the picture of light over the lighting's area (its clip, or the whole frame) with the
   multiplying blend.

**What it costs**:

- **Nothing, without lights.** A list with no `Lighting` takes none of the steps below.
- **Half the resolution** for the picture of light, a quarter of the pixels: light is soft, and
  nobody sees the difference.
- **Three steps per lighting**, however many lights it has: a clear, one draw call for all its
  lights, and a full-screen multiply.
- **The texture is kept**, and made again only when the window changes size.

Measured as the backdrops were (llvmpipe, 1280 × 760), a frame of twenty panels takes 1.1 ms,
and 3.0 ms with eight lights. A graphics card does the same work in a fraction of that.

OpenGL ES (Android and the web) draws them the same way, with what OpenGL ES 2 has: a texture to
draw into and two blends.

The 3DS draws them too, in its own way ([its guide](8-3ds.md#2d-lights)).

Metal draws a flat interface's lights the same way, and lights 3D scenes with point lights as OpenGL
does. That code was written on Linux, where Metal cannot be built: it waits for a check on a Mac
(`go test ./backend/metal` compiles its shaders there). Lights in an overlay over a 3D scene are
left unlit on Metal for now, like its backdrops there.

---

[← The overlay](3-overlay.md) · [All the documentation](../1-overview.md)
