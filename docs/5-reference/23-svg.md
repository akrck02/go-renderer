# svg

```go
import "github.com/akrck02/go-renderer/svg"
```

Package svg reads SVG pictures, the format icon sets are drawn in, and draws
them into pictures of any size. It reads the part of SVG that icons use: paths
and basic shapes, groups, transforms, uses of a shape, fills, and strokes with
their caps, joins and dashes, in plain colours. What it does not draw (text,
masks, clip paths, filters) is left out without failing, and a gradient is drawn
in one colour.

Where each part is read or drawn:
  - read.go: Read and the Drawing it returns
  - document.go: the XML elements, their groups, uses and definitions
  - attributes.go: the attributes and style properties the reader knows,
    read from an element
  - percents.go: lengths in percent, read as shares of the viewport an element
    is drawn in
  - gradients.go: gradients, painted as the average of their stops
  - shapes.go, pathdata.go, arc.go and transform.go: basic shapes, path data,
    elliptic arcs and transforms, read into outlines
  - look.go: fills, strokes and their colours, as an element inherits them
  - stroke.go and dashes.go: a stroke's outline, with its caps, joins and dashes
  - geometry.go: the points and runs the outlines are made of
  - aspect.go: a view box fitted into a picture or a nested svg, as
    preserveAspectRatio says
  - picture.go and rasterise.go: a Drawing laid on a canvas, and its outlines
    filled
  - errors.go: the failure codes

### Constants and variables

```go
var (
	// NotAnSVG is a document that is not SVG: not XML, or not an <svg> at its root.
	NotAnSVG = failure.Define("svg.not-an-svg", "the document is not an SVG picture")
	// BadPath is a path's data (its d) that does not follow SVG's path grammar.
	BadPath = failure.Define("svg.bad-path", "the path's data cannot be read")
	// TooDeep is a document whose elements are nested deeper than are read.
	TooDeep = failure.Define("svg.too-deep", "the document's elements are nested deeper than are read")
	// TooManySteps is a document whose shapes hold more steps (lines, curves, moves) together
	// than are read: a long path used many times, or a file made to take the reader's memory.
	TooManySteps = failure.Define("svg.too-many-steps", "the document's shapes hold more steps than are read")
)
```

Codes of the errors svg returns.

### Drawing

Drawing is an SVG document read: its shapes, in the order they are painted, in the units of its view box.

```go
type Drawing struct {
	// Has unexported fields.
}
```

| Function or method | |
|---|---|
| `func Read(source []byte) (*Drawing, error)` | Read reads an SVG document. |
| `func (drawing *Drawing) Picture(width, height int) *draw2d.Image` | Picture draws the drawing into a picture of a size in pixels, in its own colours. |

---

[← Reference](0-packages.md) · generated from the doc comments by `generate.py`
