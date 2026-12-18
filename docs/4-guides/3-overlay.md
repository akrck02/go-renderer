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
other, the one nearer the camera wins and the other waits until there is room. So a crowded view
stays readable instead of turning into a pile of pills. Labels also stay clear of the header and the
notices.

## The header and the notices

`Overlay.Header` is a list of lines (`scene.HeaderLine`: icon, text, tint). They are shown in a
card at the top-left corner. The first line is a little bigger and bolder, for a clock or a title.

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

The idea behind the overlay's speed is that **everything is a rectangle cut from one picture**. A
letter, an icon, a pill's rounded corner: each is a small grey mask kept in one texture, the
**atlas**. A frame is a list of rectangles that each show a piece of it. A GPU draws thousands
of rectangles from one texture in a single call, so a busy overlay costs about what an empty one
does.

The overlay is the last pass of the OpenGL scene renderer, after the scene, the sky and the water,
in three steps.

**1. Layout** (package `overlay`, plain Go, no graphics context). Every label's anchor is
projected to the screen and the labels are sorted nearest first. Then the header, notices, labels
and drawing are cut into rectangles of the atlas. Text is laid out as a draw list's is: the same
kerning, emoji and fonts ([text and fonts](17-text-and-fonts.md)). A line is laid out only as far as
the frame, so text above, below or right of it costs nothing.

**2. The atlas.** It holds the glyphs of the text, the icons, and the rounded corners of the pills
(a disc, a ring and a soft shadow of each size). Colours (pictures and emoji) live in a second
atlas. What it holds is chosen so the atlas stays small:

- **Drawn when first needed, at the size shown.** Text stays crisp, and a new size costs only the
  letters the text writes, not the alphabet. That matters in a pinch or a zoom, where nearly every
  frame shows a new size.
- **Large things are stretched.** Text larger than 256 pixels is drawn at 256 and stretched, a
  little softer at its edges: a glyph a million pixels tall would fill gigabytes. Text of size 0,
  below it or not a number draws and measures nothing.
- **Emptied before it grows.** When a frame finds the atlas full, it empties it and paints that
  frame again, so the atlas holds what the frame shows. It doubles only when one frame's pictures
  do not fit. A zoom from 1× to 3× passes through some two hundred text sizes: kept, they would grow
  the atlas to 8192 pixels a side; emptied, it stays at 512.
- **Doubled for what comes back.** When what it let go comes back twice running (two sizes shown
  in turn, a pinch rocking back and forth), the atlas doubles instead, so they settle in it.

**3. Drawing.** The atlases are uploaded when they changed, and only the area that changed when
the atlas kept its size: typing sends its new letters, not the whole atlas. Every rectangle
becomes two triangles in screen pixels, with alpha blending and no depth test. It is one draw call,
cut in two at each frosted backdrop and each 2D light (below).

**Pills of any size from one disc.** A pill is nine pieces of the disc: four corners that keep
their size, and stretched edges between them. A corner rounder than 256 pixels (a map's pin zoomed
in) stretches the 256-pixel disc's quarter, a little softer at the edge, so zooming makes no new
picture. Soft shadows do the same. A thin border cannot: stretched, it would fade into a haze. So
a border up to 74 pixels thick, or up to 200 while under 15 % of its radius, has its corners cut
into strips. Each strip is 12 pixels across, copied pixel for pixel from a 256-pixel ring at the
same angle.
The line stays crisp, each edge within a pixel of its place, and only the strips the frame shows
are drawn.

On a high-density screen one window pixel is two framebuffer pixels; the viewer sets
`SceneRenderer.OverlayScale` so the overlay keeps its size.

The colours aim for calm and contrast. The pills are white at 92 % opacity, with a thin border and
a soft shadow. The text is dark (`#18212e`). Colour is only where it means something: the icon and
the badge.

## Free drawing: `Overlay.Drawing`

For anything else drawn over the view (panels, buttons, a status bar), a program fills a draw list
of its own. Pictures, frosted glass and 2D lights are drawn there too. All of it is in
[drawing over the view](19-drawing-over-the-view.md).

---

[← All the documentation](../1-overview.md)
