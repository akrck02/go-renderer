# 🏷️ The overlay: labels, header and notices

Sometimes a picture needs words. Which boat is the ferry? What time is it in the harbour? Did the
lighthouse just switch on? The **overlay** answers those questions with small, light labels drawn
over the 3D view, a header pinned to the top-left corner and short notices that fade away.

<p align="center">
  <img alt="Where each part goes: the header in a card at the top-left corner with one line per pinned item, notices under it (newest first, fading after a few seconds), and a label (an icon and a text in a light pill, with a badge under it) above the thing it belongs to" src="../images/overlay-layout.svg" width="880">
</p>

It is **visual only**: nothing on it can be clicked. It is part of the scene (`Scene.Overlay`), so
any program that changes the scene can change it, and headless captures (`visor -capture`)
include it.

## Labels

<p align="center">
  <img alt="A real label from the sample island: a house icon and the text Harbour house in a white pill, the badge open under it, above the house it belongs to" src="../images/label.png" width="360">
</p>

A `scene.Label` floats above something in the world:

| Field | Meaning |
|---|---|
| `Node` | The node it follows: it moves with the node's world transform and hides with it |
| `Point` | Where it stands when there is no `Node` (a world position) |
| `Height` | How far above the anchor, in world units: the top of a box, the roof of a house |
| `Text` | A short text, cut with "…" when it is very long |
| `Icon` | The name of a [Lucide](https://lucide.dev/icons) icon (`anchor`, `sailboat`, `clock`…), drawn before the text or alone in a circle |
| `Badge` | A very short text in a small pill under the label: `7/10`, `open` |
| `Tint` | Colour of the icon and the badge (`graphics.Vector(draw2d.MustHex("#2563eb"))`); the text stays dark |
| `Display` | Write the text in the display font (`Fonts.Display`), as a theme's titles |
| `Hidden` | Keep it, but do not draw it |

```go
lighthouse := &scene.Label{Node: lighthouseNode, Height: 30, Text: "Lighthouse", Icon: "lighthouse"}
world.Overlay.AddLabel(lighthouse)
lighthouse.Badge = "lit"                 // change it whenever you like
world.Overlay.RemoveLabel(lighthouse)
```

Labels keep **the same size on screen** however far the camera is, and they are drawn only when
their anchor is in front of the camera and inside the window. When two labels would cover each
other, the one nearer the camera wins and the other waits until there is room: a crowded view stays
readable instead of turning into a pile of pills. Labels also stay clear of the header and the
notices.

## The header and the notices

`Overlay.Header` is a list of lines (`scene.HeaderLine`: icon, text, tint) shown in a card at the
top-left corner; the first line is a little bigger and bolder, for a clock or a title.

Notices are short messages under the header:

```go
world.Overlay.AddNotice("anchor", "Boat 4 moored at the north quay", graphics.Vector{})
```

They show newest first, at most `MaximumNotices` at a time (5 by default), for
`NoticeDuration` seconds (6 by default), fading out over their last second. Their time is the
overlay's own `Clock`, which the viewer advances at every step, so a paused or slowed program does
not lose its notices early.

## Changing it while the scene is shown

`viewer.Run` calls your update function on the same goroutine that draws, between frames, so the
update function can add, change and remove labels, lines and notices freely, with no locking.

## From a glTF file

A file can carry labels too, in its node extras (see [glTF extras](4-gltf-extras.md)): `label`,
`icon`, `badge`, `label_color` and `pinned`. It is a handy way to try the overlay with `cmd/visor`
alone.

## How it is drawn

The overlay is the last pass of the OpenGL scene renderer, after the scene, the sky and the water:

1. **Layout** (package `opengl/overlay`, plain Go, no graphics context needed): every label's
   anchor is projected to the screen, the labels are sorted nearest first, and the header, notices,
   labels and drawing are cut into rectangles of one **atlas**. Their text is laid out as a draw
   list's is: the same kerning, emoji and fallback fonts.
2. **The atlas** is a single grey image holding coverage masks: the glyphs of the text (Go Regular,
   Medium, Bold and Mono Bold from `golang.org/x/image/font/gofont`, or a program's own fonts), the
   icons (the Lucide icon font) and the rounded corners of the pills (a disc, a ring and a soft
   shadow of each size). A glyph is drawn into it the first time it is needed, at the exact pixel
   size it is shown at, so text stays crisp. Only the characters a text writes are drawn: a new
   size costs its few letters, not the alphabet, which matters in a pinch or a zoom, where nearly
   every frame shows a new size. Text larger than 256 pixels is drawn at 256 and stretched, a
   little softer at its edges, as a large corner is: a glyph a million pixels tall would fill
   gigabytes. Text of size 0, below it or not a number draws and measures nothing. A line is
   laid out only as far as the frame: one above, below or right of it, or the rest of a pasted
   file past its edge, costs nothing. When a frame finds the atlas full, it first empties it and paints that frame again, so it holds what the
   frame shows; it doubles only when one frame's pictures do not fit. A zoom from 1× to 3× passes
   through some two hundred text sizes: kept, they would grow the atlas to 8192 pixels a side;
   emptied, it stays at 512. Emptying is for sizes left behind, though: when what it let go
   comes back twice running (two sizes shown in turn, a pinch rocking back and forth), the atlas
   doubles instead, so they settle in it rather than being drawn again at every frame. Colours
   (pictures and emoji) live in a second atlas.
3. **Drawing**: the atlases are uploaded when they changed, only the area that changed when the
   atlas kept its size (typing sends its new letters, not the whole atlas), and every rectangle
   becomes two triangles, in screen pixels, with alpha blending and no depth test. It is one draw
   call, cut in two at each frosted backdrop and each 2D light (below). Pills of any width are built from the
   disc as nine pieces: four corners that keep their size and stretched edges. A corner rounder
   than 256 pixels (a map's pin zoomed in) stretches the 256-pixel disc's quarter, a little softer
   at the edge, so zooming costs no memory and no new disc for every radius. Borders and soft
   shadows do the same, except a border up to 74 pixels thick, or up to 200 while it is under 15%
   of its radius: stretched, it would fade into a soft haze, so its corners are cut into strips 12
   pixels across, each copied pixel for pixel from a 256-pixel ring at the same angle, the band's
   outer half lined up on its outer edge and its inner half on its inner edge, a whole number of
   pixels from the screen so the GPU's smooth sampling adds no blur. The line stays crisp and
   strong, each edge within a pixel of its place, only the strips the frame shows are drawn, and a
   zoom adds no picture (a border that thickens with the zoom adds one for every 25 pixels).

**Fonts.** Each painter, measurer and renderer that draws text is given an `overlay.Fonts` when it
is made: a font file for each weight, and the folders of the system's fonts. Its zero value,
`overlay.Fonts{}`, is the default: the Go fonts and the system's usual folders. A brand's fonts go
in the same value, so two windows can draw in two fonts, and nothing is read when the package is
imported. Give the measurer the fonts the renderer draws with, so what is measured is what is drawn.

**Smaller fonts.** The whole Go fonts and Lucide are built into every program: about 650 KB of a
web page's compressed download, the icon font alone 416 KB. A program that must download little
can be built with the `smallfonts` tag (`go build -tags smallfonts`). The Go fonts are then cut
to Latin-1 and the signs the overlay draws on its own, about 18 KB each. Lucide is cut to
`lucide.SmallIcons`, about sixty common icons in 20 KB. What a cut font keeps is drawn pixel for
pixel as before, and a test checks that it is. What it leaves out goes to the system's fonts, as
any missing character does; in a browser, which has none to read, it is drawn as a question mark.
An icon outside `SmallIcons` draws nothing and is reported once. A brand's own fonts, given in `Fonts`, are kept whole
either way. `opengl/overlay/smallfonts/cut.go` cuts them again (with fontTools' `pyftsubset`)
after the fonts or `SmallIcons` change. The sample island in a page goes from 2.37 MB compressed
to 1.72 MB.

**A program's own fonts.** A program that always brings its text fonts (an Android app drawing
with the phone's Roboto) need not carry the Go fonts: built with the `ownfonts` tag, the overlay
embeds none. `Fonts.Regular` must then be given, or `NewPainter` and `NewMeasurer` return
`overlay.font-missing`; each other weight left empty is drawn with the Regular, a bold as a
made-up one. Lucide stays, so icons draw as before, with nothing more to give. A program that
brings its own icon font too, or draws no icons, adds the `ownicons` tag, which leaves Lucide
out: icons then come only from `Fonts.Icons`, Lucide's own font or a part of it
(`lucide-small.ttf` is 20 KB), and with none given an icon draws nothing and one warning says
why. `Fonts.Icons` replaces the built-in Lucide in any build. The tags go together with
`smallfonts` too: `ownfonts` with `smallfonts` keeps only `SmallIcons`. Go UI's Android library,
stripped, is 6.41 MB (2.60 MB compressed); 5.77 MB (2.31 MB) with `ownfonts`, and 4.87 MB
(1.89 MB) with both tags.

**Other scripts.** The Go fonts (or a program's own) have Latin, Greek and Cyrillic.
A character they lack (Chinese, Arabic, Devanagari, a symbol) is drawn with one of the system's
fonts, as a system's own text is: `Fonts.Folders`, by default `DefaultFontFolders()`, are
Android's `/system/fonts`, or the desktop's usual folders. The font is found by the name of its file, which names its script (`NotoNaskhArabic`,
`NotoSansCJK`, from Go's `unicode` tables); a character of no named font is looked for in every
file under 8 MB, the last resort. Files are read the first time a character needs them, and a font
found is kept, shared by every painter and measurer. Letters are drawn one after another, left to
right: Arabic letters are not joined yet, and right-to-left text is not turned round.

**Mapped, not copied.** On macOS, Linux and Android, a fallback or colour emoji font file is
mapped into memory rather than read into it: the system reads only the pages of the glyphs drawn,
shares them with every other program using that font, and drops them when memory runs short. A
font file holds thousands of glyphs and an interface draws a few dozen, and the files are large:
macOS's colour emoji is about 180 MB, and reading the fallbacks of a few scripts whole costs some
20 MB here. A file looked in for a character it lacks is let go at once. Windows and the browser
read files whole.

One risk comes with it: a font file cut shorter, in place, while a program has it mapped (`cp`
empties a file before writing it again) loses pages, and touching one faults (`SIGBUS`), which would
end the program. Every read of a mapped font goes through `fontfiles.ReadMapped`, which turns that
fault into an error: the glyph is not drawn, and the program goes on. An emoji not drawn so is
asked for again, so it is drawn once the file is whole again. A colour font file that cannot be
read when the first emoji is asked for (`cp` still writing it) is tried again once its size or
time changes. The fonts `SystemFonts`
hands out are read whole instead, as whoever takes them reads them unguarded; they cost about
2 MB of memory here (the regular, bold and monospace files), and macOS's interface font is 7.5 MB.

**Emoji** are drawn in their own colours, from the system's colour emoji font: each is a PNG in
the font's `CBDT` table, found through `CBLC` and `cmap`, which `internal/colourfont` reads (`x/image` does
not). An emoji becomes a picture in the picture atlas, scaled once to each size it is drawn at, and
is drawn with the text, faded as the text is, in a label as in a draw list. An emoji by default
(Unicode's `Emoji_Presentation`: a face, a pictograph, ✅, ⭐, ⚽) is drawn as a picture before any
outline of it, as a browser draws it; another character (☺, ✔) is when
it is followed by `U+FE0F` (❤️) or when no font has an outline of it, and an emoji followed by
`U+FE0E` (⚡︎) keeps a font's outline when one has it, as text. The variation selectors,
the zero width joiner, the soft hyphen (a line never breaks, so it never shows) and the tag
characters are not drawn; sequences joined by them (a family, a skin tone, England's flag after the
black flag) show as their parts, as the font's ligatures are not read. Neither are control
characters, a byte order mark, or the marks that steer breaking and direction (`U+200B`, `U+200E`,
`U+202E`…), left in a text from a file or a terminal; a tab or a line break inside a line is drawn
as a space, as a canvas draws it, since a line of the overlay never breaks. Only files named as fonts (`.ttf`, `.otf`, `.ttc`,
`.otc`) are read, and they are tried in turn, the one for flags alone last.

Some systems draw their emoji from vector outlines (COLRv1), which are not read here. Android 13 and
later keep the pictures too, in `NotoColorEmojiLegacy`, but a newer phone, or one whose maker ships
its own emoji font, may have no file the overlay can read. For those, a platform can draw the
emoji itself: `overlay.UseSystemEmoji(drawer)` sets a function the overlay asks for an emoji no font
file has, once per emoji and size. The `android` package sets it before `main` runs, and Android's
own canvas draws the emoji (see [On Android](6-android.md)). Without a font file or a drawer, the
character is a question mark.

In a **browser** a program cannot read the system's font files, but the browser draws with them.
So each emoji is drawn by the browser, on a canvas that is never shown, and read back as a picture,
once per size; from there it goes the same way. To tell a colour emoji from a letter, the browser
draws it twice in two colours: a colour emoji keeps its own, a letter takes the fill's and is left
to the text's fonts. See [In a web browser](5-web.md) for the page that shows them.

On a high-density screen one window pixel is two framebuffer pixels; the viewer sets
`SceneRenderer.OverlayScale` so the overlay keeps its size.

The colours aim for calm and contrast: white pills at 92 % opacity with a thin border and a soft
shadow, dark text (`#18212e`), and colour only where it means something (the icon and the badge).

## The icons

The icons come from [Lucide](https://lucide.dev) (ISC licence), copied from the `lucide-static`
npm package into `opengl/overlay/lucide`: the font `lucide.ttf`, its licence and a generated table
from names to characters. `opengl/overlay/lucide/generate.go` explains how to update them. An
unknown icon name draws nothing and is reported once in the log; so does one outside
`lucide.SmallIcons` in a program built with the `smallfonts` tag (see *Smaller fonts* above),
and one the font given in `Fonts.Icons` lacks, as a cut of Lucide does. In a program built with
the `ownicons` tag that gives no `Fonts.Icons`, one warning covers every icon. Which icons draw
is the icon font's to say: the whole `lucide.ttf` given to a `smallfonts` build draws every icon.

## Free drawing: `Overlay.Drawing`

Labels, the header and notices are laid out by the renderer. For anything else drawn over the view
(panels, buttons, a status bar) a program fills a **draw list** of package `draw2d` every frame and
sets `world.Overlay.Drawing` to it once. It is painted last, over the labels.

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

Commands wholly outside the current clip are left out as they are added, so the rows of a long
scrolled list out of sight cost nothing to paint; a text goes when its line misses the clip above
or below, or starts past its right edge. `Fingerprint(seed)` sums up a list in one number: a window
that draws on demand compares it with the last frame's to skip a frame that would look the same.

Coordinates are **layout pixels** from the top-left corner, the same units as the cursor in
`input.State`; on a high-density screen the renderer doubles them, so sizes match on every screen
and text is drawn at its real pixel size. Shapes use the same atlas as the labels (the disc, ring
and shadow pictures, cut into nine pieces). Clipping is done on the processor: each rectangle is
cut, and its atlas coordinates with it.

To lay text out before drawing it, `overlay.NewMeasurer(overlay.Fonts{})` measures a line exactly as it will be
painted (`MeasureText(text, size, weight, scale)`); it needs no graphics context. Every command, with paths and strokes, is in [drawing in 2D](9-drawing-in-2d.md). Interface
libraries such as [Go UI](https://github.com/akrck02/go-ui) build on these two pieces.

### Pictures

A picture is a `draw2d.Image`: `draw2d.DecodeImage(reader)` reads a PNG, JPEG or GIF (a file the
program embeds), refusing one that declares more than 16,384 × 16,384 pixels
(`draw2d.picture-too-large`) before making its pixels; `draw2d.NewImage(picture)` takes an
`image.Image`, and `draw2d.NewBlankImage` makes one whose pixels the program writes itself. Keep it
between frames: its pixels are uploaded once. To show other pixels in it (a video's next frame),
write them into `Pixels` and call `Changed`; only its own area is uploaded again. Pixel art sets
`Sharp`: scaled up, its pixels stay square blocks instead of blending into their neighbours. The
shaders read such a picture at the middle of its nearest pixel; the quads say so by adding a large
offset (`SharpPictureOffset`, in the module's `internal/shading`) to their picture position, so
every other picture is read smoothly and the vertices keep their layout.

Pictures sit side by side in a second atlas, of colours (`overlay.Pictures`, RGBA, made with the
first picture). A picture's quads read their colours there and their coverage in the grey atlas,
as any rounded rectangle does, so corners and clips work as for every other shape. Photos larger than 2048 pixels are scaled down to it as they are
copied in; the atlas grows to 4096 pixels, and when even that is full it is emptied and holds only
the pictures of the frame being drawn. On a device whose largest texture is smaller, both atlases
stop there; what still finds no room is not drawn, and `overlay.atlas-full` says so once (see
[when the device is small](15-when-the-device-is-small.md)).

A program that is only an interface, with no scene, uses `opengl.FlatRenderer`: it clears the
window to a background colour and paints a draw list, with the same atlases.

The last step, from quads to pixels, is written once, in `gles`, for OpenGL ES. The desktop's
OpenGL draws it too: `opengl` hands gles a small translator (`desktopFunctions`) that turns each
OpenGL ES call into its OpenGL 4.1 one, rewrites the shaders' GLSL ES 1.00 into GLSL 4.10 as they
are compiled, and keeps the vertex array object a desktop context needs and OpenGL ES 2 has not.
Going through an interface costs nothing that can be measured: a call through it takes the same
22.7 ns as a direct one, and a frame makes 28 of them (61 with eight lights).

### Frosted glass: backdrops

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
  sixteenth of the screen's side, so the blur itself works on under half a percent of the pixels;
  halving is a cheap, smooth average of four pixels into one. What is left is moving the frame
  once: it is copied into a texture first, then halved, as OpenGL ES 2 cannot copy and shrink at
  once; the desktop's OpenGL draws the same code.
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
something changes, as Go UI's window does, pays it only on the frames it draws; over a 3D scene,
which draws every frame, it is paid every frame. A blur of 0 asks for no backdrop at all, so a
system that asks for less transparency costs nothing.

Not done yet: Metal blurs a flat interface's backdrops but not those over a 3D scene, which it
leaves out (the panels show unblurred); a multisampled OpenGL window cannot be copied that way
(no program of the stack asks for one); and the snapshot is the whole frame, where copying only
the area under the panels would save more on large windows. In gles, a frame wider or taller than
the device's largest texture leaves its backdrops unblurred, said once as
`gles.backdrop-unblurred`.

### Light: 2D lights

A 2D game looks flat until something is lit: a lamp's warm circle in a dark room, a sign that
glows. Painting a halo over the picture cannot do it, because light also has to *darken* what it
does not reach. So lights work the way Unity's 2D lights do: they are added together into a
**picture of light**, which starts at an ambient colour, and then the frame is **multiplied** by it.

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

Metal draws a flat interface's lights the same way, and lights 3D scenes with point lights as
OpenGL does. That code was written on Linux, where Metal cannot be built: it waits for a check on
a Mac (`go test ./metal` compiles its shaders there). Lights in an overlay over a 3D scene are left
unlit on Metal for now, like its backdrops there.

---

[← All the documentation](../1-overview.md)
