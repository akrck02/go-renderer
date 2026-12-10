package svg

import (
	"encoding/xml"
	"strconv"
	"strings"

	"github.com/akrck02/go-renderer/failure"
)

// documentReader follows a document's elements, each placed and painted by the groups around it.
type documentReader struct {
	drawing   *Drawing
	frames    []frame
	rootSeen  bool
	gradients map[string]*gradient
	gradient  *gradient // the gradient whose stops are being read
	pathError error     // the first path that could not be read
	// definitions are the shapes with an id, which a use paints again
	definitions map[string]definition
	// usedOutlines are the steps of the shapes uses painted, by id, read once and shared by every
	// use whose data is the same: shapes only read their steps, and a path used thousands of
	// times would otherwise be read and kept thousands of times
	usedOutlines map[string]outline
	stepCount    int     // the steps of every shape kept so far
	looks        []*look // the looks the shapes are painted with, each kept once
}

// outline is a shape's data and the steps read from it.
type outline struct {
	data  string
	steps []step
	err   error
}

// largestNesting is how many elements deep, one inside another, a document may go. Icons nest a
// few groups; each level keeps its look and placement while it is open, so a million <g> in 7 MB
// took a gigabyte.
const largestNesting = 1024

// largestStepCount is how many steps the shapes of a document may hold together, about a million:
// an icon holds thousands, and a few kilobytes of uses of one long path could otherwise make
// hundreds of millions, gigabytes to keep and seconds to draw.
const largestStepCount = 1 << 20

// definition is a shape with an id: its element's name and attributes, as written.
type definition struct {
	name string
	all  attributes
}

// shapeElements are the elements that are a shape, which a use may paint.
var shapeElements = map[string]bool{"path": true, "rect": true, "circle": true, "ellipse": true, "line": true, "polyline": true, "polygon": true}

// take reads one token of the document.
func (reader *documentReader) take(token xml.Token) error {
	switch element := token.(type) {
	case xml.StartElement:
		return reader.start(element)
	case xml.EndElement:
		return reader.end(element)
	}
	return nil
}

// end reads an element's closing, which must close the element opened last: the decoder reads
// tokens raw, as Token's checks would box every token a second time.
func (reader *documentReader) end(element xml.EndElement) error {
	if len(reader.frames) == 0 || reader.frames[len(reader.frames)-1].name != element.Name {
		return failure.Wrap(NotAnSVG, "</"+element.Name.Local+"> closes no element opened", nil)
	}
	if element.Name.Local == "linearGradient" || element.Name.Local == "radialGradient" {
		reader.gradient = nil
	}
	reader.frames = reader.frames[:len(reader.frames)-1]
	return nil
}

// start reads an element's opening: the root's view box, a gradient's stops, a shape.
func (reader *documentReader) start(element xml.StartElement) error {
	name, all := element.Name.Local, attributesOf(element)
	isRoot := !reader.rootSeen
	if isRoot && name != "svg" {
		return NotAnSVG
	}
	if isRoot {
		reader.rootSeen, reader.drawing.viewBox = true, viewBoxOf(&all)
	}
	if len(reader.frames) >= largestNesting {
		return failure.Wrap(TooDeep, "more than "+strconv.Itoa(largestNesting)+" elements inside one another", nil)
	}
	around := frame{look: startingLook, placement: identity, viewBox: reader.drawing.viewBox}
	if len(reader.frames) > 0 {
		around = reader.frames[len(reader.frames)-1]
	}
	if shapeElements[name] && all.get("id") != "" { // as written, for a use to read in its own viewport
		reader.definitions[all.get("id")] = definition{name, all}
	}
	geometry := all // the root's width and height are shares of a window the drawing does not know
	if !isRoot {
		geometry = geometryIn(&all, around.viewBox)
	}
	inside := frame{name: element.Name, look: around.look.with(&all), placement: around.placement.then(readTransform(all.get("transform"))),
		hidden: around.hidden, viewBox: around.viewBox}
	if name == "svg" && !isRoot {
		inside = inside.viewport(&geometry)
	}
	inside.hidden = inside.hidden || hiddenElements[name] || all.get("display") == "none"
	reader.frames = append(reader.frames, inside)
	reader.readGradient(name, &all)
	if name == "use" && !around.hidden && all.get("display") != "none" {
		return reader.addUse(all.get("href"), geometry.number("x"), geometry.number("y"), frame{look: around.look.with(&all), placement: around.placement.then(readTransform(all.get("transform"))),
			viewBox: around.viewBox})
	}
	if inside.hidden || inside.look.invisible {
		return nil
	}
	return reader.addShape(name, &geometry, inside)
}

// addShape keeps a shape, its outline placed where its groups put it.
func (reader *documentReader) addShape(name string, geometry *attributes, inside frame) error {
	data := shapeData(name, geometry)
	if data == "" {
		return nil
	}
	steps, err := readPathData(data)
	return reader.addOutline(data, steps, err, inside)
}

// addOutline keeps a shape's steps, read from its data, and refuses the document, as every limit
// of the reader does, once the shapes hold more than largestStepCount steps. A path that could
// not be read is remembered instead: the drawing is still given, as a browser draws it.
func (reader *documentReader) addOutline(data string, steps []step, err error, inside frame) error {
	if err != nil && reader.pathError == nil {
		reader.pathError = failure.Wrap(BadPath, shortened(data), nil)
	}
	reader.stepCount += len(steps)
	if reader.stepCount > largestStepCount {
		return failure.Wrap(TooManySteps, "more than "+strconv.Itoa(largestStepCount), nil)
	}
	if len(steps) > 0 {
		reader.drawing.shapes = append(reader.drawing.shapes,
			&shape{steps: steps, placement: inside.placement, look: reader.keptLook(inside.look.resolvedIn(inside.viewBox))})
	}
	return nil
}

// keptLook is the look a shape is painted with: the one kept last when it is the same, as
// shapes next to each other mostly are, or else a new one kept.
func (reader *documentReader) keptLook(painted look) *look {
	if last := len(reader.looks) - 1; last >= 0 && reader.looks[last].sameAs(&painted) {
		return reader.looks[last]
	}
	kept := new(look) // allocated only here: a parameter whose address is kept is allocated on every call
	*kept = painted
	reader.looks = append(reader.looks, kept)
	return kept
}

// addUse paints again the shape a use refers to, placed by the use (its transform, then its x and
// y), its look the use's with its own over it, its lengths in percent shares of the use's
// viewport. A use of what is not a shape, or of what is not defined yet, paints nothing.
func (reader *documentReader) addUse(href string, x, y float64, placed frame) error {
	reference := strings.TrimPrefix(href, "#")
	defined, found := reader.definitions[reference]
	if !found {
		return nil
	}
	shape := &defined.all
	if shape.get("display") == "none" { // the copy keeps the shape's display, as a browser's does
		return nil
	}
	shift := transform{1, 0, 0, 1, x, y}
	placed.placement = placed.placement.then(shift).then(readTransform(shape.get("transform")))
	placed.look = placed.look.with(shape)
	if placed.look.invisible { // hidden by the use or its groups, unless the shape shows itself again
		return nil
	}
	geometry := geometryIn(shape, placed.viewBox)
	data := shapeData(defined.name, &geometry)
	if data == "" {
		return nil
	}
	read, found := reader.usedOutlines[reference]
	if !found || read.data != data {
		read.data = data
		read.steps, read.err = readPathData(data)
		reader.usedOutlines[reference] = read
	}
	return reader.addOutline(data, read.steps, read.err, placed)
}

// viewport is the frame an svg inside another gives what it holds: placed at its x and y, its
// view box fitted into its width and height, which are its parent's when not given. One of no
// size draws nothing, as the root's does.
func (inside frame) viewport(all *attributes) frame {
	width, height := length(all.get("width"), inside.viewBox.width), length(all.get("height"), inside.viewBox.height)
	box := rectangle{0, 0, width, height}
	if values := numbers(all.get("viewBox")); len(values) == 4 && values[2] >= 0 && values[3] >= 0 {
		box = rectangle{values[0], values[1], values[2], values[3]}
	}
	if !(width > 0 && height > 0 && box.width > 0 && box.height > 0) {
		inside.hidden = true
		return inside
	}
	at := transform{1, 0, 0, 1, all.number("x"), all.number("y")}
	inside.placement = inside.placement.then(at).then(fitted(box, width, height))
	inside.viewBox = box
	return inside
}

// viewBoxOf is the area of the document its shapes are drawn in: its viewBox, or else its width
// and height, or else SVG's 300 by 150. A viewBox of no width or height is kept, and draws
// nothing, as SVG says; a negative one is an error, and is not read.
func viewBoxOf(all *attributes) rectangle {
	if values := numbers(all.get("viewBox")); len(values) == 4 && values[2] >= 0 && values[3] >= 0 {
		return rectangle{values[0], values[1], values[2], values[3]}
	}
	width, height := all.number("width"), all.number("height")
	if width <= 0 || height <= 0 {
		return rectangle{0, 0, 300, 150}
	}
	return rectangle{0, 0, width, height}
}

// shownPathLength is how much of a path an error shows: enough to find it, not kilobytes of it
const shownPathLength = 40

// shortened is the start of a path, for an error.
func shortened(data string) string {
	if len(data) <= shownPathLength {
		return data
	}
	return data[:shownPathLength] + "…"
}
