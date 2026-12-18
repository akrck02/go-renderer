# 🖼️ Drawing an SVG icon

This guide is for a Go programmer who wants to show icons drawn by someone else: a file icon, a
logo, a set made for an editor. At the end you will know how to read an SVG file and draw it at
the size you need. You will also know what happens between the two.

## The shortest program

`svg.Read` reads the document once; `Picture` draws it at a size in pixels, as a `draw2d.Image`
that a `draw2d.List` (or Go UI's `Image`) shows like any other picture:

```go
source, err := os.ReadFile("icons/lighthouse.svg")
if err != nil {
	return err
}
drawing, err := svg.Read(source)
if err != nil {
	return err
}
picture := drawing.Picture(32, 32) // keep it: draw it again only when the size changes
list.Image(picture, draw2d.Rectangle{X: 10, Y: 10, Width: 16, Height: 16}, 0, draw2d.Color{1, 1, 1, 1})
```

Here a 16-pixel icon is drawn into a 32-pixel picture, so it stays sharp on a screen of twice the
density. `ExampleDrawing_Picture`, in `svg/example_test.go`, does the same with an icon written
inline and checks the pixels it paints.

Drawing is the slow part, about a millisecond for a stroked icon at 32 pixels. Do it once per
size, never every frame, as the overlay does with the letters of a font.

## What it reads, and what it leaves out

Icon sets use a small part of SVG, and that part is what `svg` reads:

- paths with every command, rectangles, circles, ellipses, lines and polygons;
- groups that pass their colours and their transforms down;
- fills by either rule;
- strokes with their caps, joins and dashes;
- `use` of a shape defined elsewhere, unless the use or a group around it is hidden
  (`display: none`, `visibility: hidden`);
- `preserveAspectRatio`, which places a view box in a picture of another shape: aligned to a
  side or the middle, fitted whole (`meet`) or covering it (`slice`), or stretched (`none`).

Lengths may be plain numbers, pixels or the absolute units `in`, `cm`, `mm`, `pt` and `pc`. They
are read at 96 pixels to the inch, as CSS has it; `em` and `ex` are not read.

What it does not draw it leaves out quietly: text, masks, clip paths, filters. A few things it
draws more simply than a browser:

- A gradient is drawn in the plain colour of its stops' average, which at 16 pixels is hard to
  tell from the real thing. A colour after it (`url(#shade) #00ff00`) is painted when the
  gradient is not found.
- Colours are read as `#rgb`, `#rrggbb`, `#rrggbbaa`, `black`, `white`, `none`, `transparent`
  and `currentColor` (black, as an icon has no text around it). `rgb(…)` and CSS's other names
  are skipped: the shape keeps the colour it would have without them, its group's or SVG's
  default. The icon sets we checked use none of them.
- Opacity fades each shape on its own, not its group as one picture. Overlapping shapes of a
  half-faded group darken where they meet, and a shape's fill shows through the inner half of its
  stroke.
- A dash that runs over a closed outline's start is cut there, into two dashes with caps.
- A dash pattern it cannot read (`4 x 2`, `inherit`) keeps the dashes from before, its group's
  or none, as CSS ignores a value it cannot read.
- An svg inside another cuts nothing away at its edges, so what a `slice` puts outside it shows.

Icon themes come from anyone, so nothing in a document may stop or slow the program. Numbers no
icon needs (a radius of `1e200`, a width of `Inf`, dashes of a millionth of a pixel) are drawn as
near as they can be. A transform may make a point no number, as `1e308` stretched both ways becomes
infinity less infinity. Such a point is left out. Its outline runs straight from the point before
it to the next one it passes through, the end of the curve when the point was a curve's control
point. A point a transform sends to infinity is placed at the largest number instead, so a side
there fills to the picture's edge. Sizes no icon reaches are refused instead, or drawn more plainly
within the limits below, as drawing them would take gigabytes and seconds.

Drawing has two limits of its own, which no error reports. All of a picture's shapes share them,
so a document cannot multiply them by repeating itself. Past them the picture is still drawn, more
plainly:

- **Memory.** Reading allocates little more than what the drawing keeps, 56 bytes a step. A path
  is read once to count its steps and once to keep them, so a million take about 60 MiB to read.
  Each element costs about 300 bytes more: its XML, and the attributes the reader knows, kept in
  a small struct while it is read. Shapes painted alike, one after another, share one look. A
  million paths of one move, 16 MB, take about 340 MiB to read and keep 140.
- **Edges.** The steps a document reads make their own edges, the straight pieces a picture is
  filled from. There is one for each step of a fill, and for each step of a stroke a polygon of
  seven at the most (224 bytes). Reading keeps about a million steps, so a shape holds 224 MiB of
  them at the most, from a document of megabytes; an icon makes kilobytes.
- **What drawing adds.** Beyond those edges a picture may make 8 MiB: the pieces its curves are
  cut into past the first, its dashes, its round joins and its caps. As that runs short, curves
  are cut into fewer pieces, down to straight lines. The rest of a dashed line falls as it is, all
  dash or all gap. Round joins become bevels and caps become butts; no stroke is cut short. Beyond
  the picture's pixels, drawing allocates at most about four times the edges it makes.
- **Work.** Each shape is filled only over the pixels its edges reach. The work of filling it, the
  rows its edges cross and the pixels it spans, comes from a budget that grows with the picture's
  pixels. That is a second or two at 1,024 pixels a side, where an icon uses a fraction of it. A
  shape that would take more than is left is filled with one row of samples to each row of pixels
  instead of sixteen. So its edges are not smoothed from top to bottom. One that would take more
  than that is left out.

Each error has a code, so a program can tell them apart without reading their text:

| Code | When | The drawing |
|---|---|---|
| `svg.not-an-svg` | the document is not XML, or not an `<svg>` | none |
| `svg.bad-path` | a path's data breaks SVG's grammar | given, with everything that could be read, as a browser would |
| `svg.too-deep` | more than 1,024 elements inside one another | none |
| `svg.too-many-steps` | the shapes hold more than about a million lines, curves and moves together | none |

We checked it against librsvg, the library GNOME draws SVG with. We used Catppuccin's and
Material's icon sets for Zed, 6,500 icons: every one reads, and at 32 pixels they differ from
librsvg's by 0.2 % on average. `TestProbeIconsLookAsLibrsvgDrawsThem`, in `svg/picture_test.go`,
runs that comparison again. It needs both sets and ImageMagick, so in CI it skips.

## How a path becomes pixels

The interesting part is the drawing, and it fits in a few ideas.

**Everything becomes one kind of curve.** SVG has straight lines, quadratic and cubic curves, and
arcs of ellipses. The reader turns them all into moves, lines and cubic curves (`pathdata.go`,
`arc.go`); even a circle is four cubic curves. What draws them then only knows those three.

**Curves become straight pieces.** A cubic curve is cut into straight pieces that stray at most a
hundredth of a pixel from it, 256 at the most (`rasterise.go`). So close, nobody can tell the
pieces from the curve.

**A shape is filled row by row.** Each row of pixels is sampled 16 times, at 16 heights. At each
height, every edge of the shape either crosses it or not; where it crosses is a single number, the
x of the crossing. Sorted along the row, the crossings cut it into spans, and the fill rule says
which spans are inside. *Non-zero* counts edges going down as +1 and going up as −1, and is inside
where the count is not zero. *Even-odd* is inside after an odd number of crossings. A span adds to
each pixel the part of it that it covers, a sixteenth at most. Add the 16 heights, and a pixel half
covered by the shape ends up half opaque: the edges come out smooth.

**A stroke is a shape too.** A line two pixels wide is a long thin rectangle around it
(`stroke.go`). There is one polygon for each straight piece, and a circle at each end for round
caps. The join at a corner is part of the piece's polygon, its outer corner; a round join is a
circle of its own. Filled together by the non-zero rule, they are the stroke. They must all go round the same way, or where two overlap they would cancel out and
leave a hole.

**Colours are laid one over another.** Each shape is painted in its colour, as opaque as its
coverage says, over the ones before it, in the document's order.

## Alternatives we did not take

`golang.org/x/image/vector` fills paths beautifully, but only by the non-zero rule, and icon sets
use even-odd as well. `oksvg` and `rasterx` read and draw nearly all of SVG. But they are two
libraries for something that fits in a small package we can read and explain, and that is what
this repository is for.
