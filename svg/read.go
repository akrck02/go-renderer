// Package svg reads SVG pictures, the format icon sets are drawn in, and draws them into
// pictures of any size. It reads the part of SVG that icons use: paths and basic shapes, groups,
// transforms, uses of a shape, fills, and strokes with their caps, joins and dashes, in plain
// colours. What it does not draw (text, masks, clip paths, filters) is left out without
// failing, and a gradient is drawn in one colour.
//
// Where each part is read or drawn:
//   - read.go: Read and the Drawing it returns
//   - document.go: the XML elements, their groups, uses and definitions
//   - attributes.go: the attributes and style properties the reader knows, read from an element
//   - percents.go: lengths in percent, read as shares of the viewport an element is drawn in
//   - gradients.go: gradients, painted as the average of their stops
//   - shapes.go, pathdata.go, arc.go and transform.go: basic shapes, path data, elliptic
//     arcs and transforms, read into outlines
//   - look.go: fills, strokes and their colours, as an element inherits them
//   - stroke.go and dashes.go: a stroke's outline, with its caps, joins and dashes
//   - geometry.go: the points and runs the outlines are made of
//   - aspect.go: a view box fitted into a picture or a nested svg, as preserveAspectRatio says
//   - picture.go and rasterise.go: a Drawing laid on a canvas, and its outlines filled
//   - errors.go: the failure codes
package svg

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"

	"github.com/akrck02/go-renderer/failure"
)

// Drawing is an SVG document read: its shapes, in the order they are painted, in the units of
// its view box.
type Drawing struct {
	viewBox rectangle
	aspect  aspect   // how the view box is fitted into a picture (preserveAspectRatio)
	shapes  []*shape // each kept where it was made: a list of whole shapes grown by append
	// allocates five times what it holds, and a document of megabytes holds a million of them
}

// rectangle is an area in a document's units.
type rectangle struct{ x, y, width, height float64 }

// shape is an outline, in the units of the element that drew it, where its groups place it, and
// how it is painted. A stroke is drawn around the outline in those units and placed with it, so a
// transform that stretches or skews the shape stretches and skews its stroke too.
type shape struct {
	steps     []step
	placement transform
	*look     // shared by the shapes next to each other painted alike: a look is most of a shape
}

// hiddenElements hold what is not drawn where it is: definitions, masks and clips, text, pictures.
// Gradients and shapes with an id inside them are still read, for what refers to them; a use is
// drawn as the shape it refers to.
var hiddenElements = map[string]bool{
	"defs": true, "mask": true, "clipPath": true, "symbol": true, "pattern": true, "marker": true,
	"text": true, "use": true, "image": true, "foreignObject": true, "style": true, "title": true,
}

// frame is what an element passes to the ones inside it.
type frame struct {
	name      xml.Name // the element's, which its end must close
	look      look
	placement transform
	hidden    bool
	viewBox   rectangle // what lengths in percent are shares of: the nearest svg's view box
}

// Read reads an SVG document. A document that is not XML, or not an <svg>, is NotAnSVG. A path
// that cannot be read is BadPath, and the drawing is still given, with what could be read of it,
// as a browser draws it. A document nested deeper than are read is TooDeep, and one whose shapes
// hold more steps than are read is TooManySteps; neither gives a drawing, as reading on would take
// the memory or the time of a document made to exhaust them.
func Read(source []byte) (*Drawing, error) {
	decoder := xml.NewDecoder(bytes.NewReader(source))
	reader := &documentReader{drawing: &Drawing{}, gradients: map[string]*gradient{}, definitions: map[string]definition{}}
	for {
		token, err := decoder.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, failure.Wrap(NotAnSVG, "", err)
		}
		if err := reader.take(token); err != nil {
			return nil, err
		}
	}
	if !reader.rootSeen || len(reader.frames) > 0 { // an element not closed is not XML
		return nil, NotAnSVG
	}
	reader.finish()
	return reader.drawing, reader.pathError
}
