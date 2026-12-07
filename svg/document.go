package svg

import (
	"encoding/xml"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/akrck02/go-renderer/draw2d"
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
	stepCount    int // the steps of every shape kept so far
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

// gradient is a gradient's stops, drawn as their average, or another gradient's it refers to.
type gradient struct {
	stops     []draw2d.Color
	reference string
}

// take reads one token of the document.
func (reader *documentReader) take(token xml.Token) error {
	switch element := token.(type) {
	case xml.StartElement:
		return reader.start(element)
	case xml.EndElement:
		if element.Name.Local == "linearGradient" || element.Name.Local == "radialGradient" {
			reader.gradient = nil
		}
		if len(reader.frames) > 0 {
			reader.frames = reader.frames[:len(reader.frames)-1]
		}
	}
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
		reader.rootSeen, reader.drawing.viewBox = true, viewBoxOf(all)
	}
	if len(reader.frames) >= largestNesting {
		return failure.Wrap(TooDeep, "more than "+strconv.Itoa(largestNesting)+" elements inside one another", nil)
	}
	around := frame{look: startingLook, placement: identity, viewBox: reader.drawing.viewBox}
	if len(reader.frames) > 0 {
		around = reader.frames[len(reader.frames)-1]
	}
	if shapeElements[name] && all["id"] != "" { // as written, for a use to read in its own viewport
		reader.definitions[all["id"]] = definition{name, all}
	}
	geometry := all // the root's width and height are shares of a window the drawing does not know
	if !isRoot {
		geometry = geometryIn(all, around.viewBox)
	}
	inside := frame{look: around.look.with(all), placement: around.placement.then(readTransform(all["transform"])),
		hidden: around.hidden, viewBox: around.viewBox}
	if name == "svg" && !isRoot {
		inside = inside.viewport(geometry)
	}
	inside.hidden = inside.hidden || hiddenElements[name] || all["display"] == "none"
	reader.frames = append(reader.frames, inside)
	reader.readGradient(name, all)
	if name == "use" && !around.hidden && all["display"] != "none" {
		return reader.addUse(all["href"], geometry.number("x"), geometry.number("y"), frame{look: around.look.with(all), placement: around.placement.then(readTransform(all["transform"])),
			viewBox: around.viewBox})
	}
	if inside.hidden || inside.look.invisible {
		return nil
	}
	return reader.addShape(name, geometry, inside)
}

// addShape keeps a shape, its outline placed where its groups put it.
func (reader *documentReader) addShape(name string, geometry attributes, inside frame) error {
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
			shape{steps: steps, placement: inside.placement, look: inside.look.resolvedIn(inside.viewBox)})
	}
	return nil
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
	shape := defined.all            // shared by every use of the shape: only read, never written
	if shape["display"] == "none" { // the copy keeps the shape's display, as a browser's does
		return nil
	}
	shift := transform{1, 0, 0, 1, x, y}
	placed.placement = placed.placement.then(shift).then(readTransform(shape["transform"]))
	placed.look = placed.look.with(shape)
	if placed.look.invisible { // hidden by the use or its groups, unless the shape shows itself again
		return nil
	}
	data := shapeData(defined.name, geometryIn(shape, placed.viewBox))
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

// readGradient keeps a gradient's stops, wherever it is: in definitions or not.
func (reader *documentReader) readGradient(name string, all attributes) {
	switch name {
	case "linearGradient", "radialGradient":
		reader.gradient = &gradient{reference: strings.TrimPrefix(all["href"], "#")}
		reader.gradients[all["id"]] = reader.gradient
	case "stop":
		if reader.gradient == nil {
			return
		}
		colour, _, found := readPaint(strings.TrimSpace(all["stop-color"]))
		if !found {
			colour = draw2d.Color{0, 0, 0, 1}
		}
		colour[3] *= float32(alpha(strings.TrimSpace(all["stop-opacity"]), 1))
		reader.gradient.stops = append(reader.gradient.stops, colour)
	}
}

// finish paints the shapes with their gradients, found by now, and lays their opacities on.
func (reader *documentReader) finish() {
	for index := range reader.drawing.shapes {
		shown := &reader.drawing.shapes[index].look
		shown.fill = reader.resolved(shown.fill, shown.fillOpacity*shown.opacity)
		shown.stroke = reader.resolved(shown.stroke, shown.strokeOpacity*shown.opacity)
	}
}

// resolved is a paint's plain colour: its own, or its gradient's (its fallback colour when no
// gradient has its id), faded by an opacity.
func (reader *documentReader) resolved(fill paint, opacity float64) paint {
	if fill.reference != "" {
		if average, found := reader.gradientColour(fill.reference); found {
			fill.colour = average
		}
		fill.reference = ""
	}
	fill.colour[3] *= float32(opacity)
	return fill
}

// longestGradientChain is the most gradients one may take its stops from in a row: a chain
// longer than that is a loop.
const longestGradientChain = 8

// gradientColour is the plain colour of the gradient with this id, and false when no gradient
// has it, for the paint's fallback to show. A gradient found paints the average of its stops
// (stopsAverage), and nothing when it has none, as SVG says, whatever the fallback.
func (reader *documentReader) gradientColour(identifier string) (draw2d.Color, bool) {
	found := reader.gradients[identifier]
	if found == nil {
		return draw2d.Color{}, false
	}
	return reader.stopsAverage(found, 0), true
}

// stopsAverage is the average of a gradient's stops, or of the gradient it takes them from
// (href) when it has none: transparent when no gradient along the chain has any, or the chain
// is so long it is a loop.
func (reader *documentReader) stopsAverage(found *gradient, depth int) draw2d.Color {
	if len(found.stops) == 0 {
		template := reader.gradients[found.reference]
		if template == nil || depth+1 > longestGradientChain {
			return draw2d.Color{}
		}
		return reader.stopsAverage(template, depth+1)
	}
	var sum draw2d.Color
	for _, stop := range found.stops {
		for channel := range sum {
			sum[channel] += stop[channel] / float32(len(found.stops))
		}
	}
	return sum
}

// attributesOf are an element's attributes by name, the properties of its style among them,
// winning over attributes of the same name as CSS says.
func attributesOf(element xml.StartElement) attributes {
	all := attributes{}
	for _, attribute := range element.Attr {
		all[attribute.Name.Local] = attribute.Value
	}
	for declaration := range strings.SplitSeq(all["style"], ";") {
		if name, value, found := strings.Cut(declaration, ":"); found {
			all[strings.TrimSpace(name)] = strings.TrimSpace(value)
		}
	}
	return all
}

// viewport is the frame an svg inside another gives what it holds: placed at its x and y, its
// view box fitted into its width and height, which are its parent's when not given. One of no
// size draws nothing, as the root's does.
func (inside frame) viewport(all attributes) frame {
	width, height := length(all["width"], inside.viewBox.width), length(all["height"], inside.viewBox.height)
	box := rectangle{0, 0, width, height}
	if values := numbers(all["viewBox"]); len(values) == 4 && values[2] >= 0 && values[3] >= 0 {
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
func viewBoxOf(all attributes) rectangle {
	if values := numbers(all["viewBox"]); len(values) == 4 && values[2] >= 0 && values[3] >= 0 {
		return rectangle{values[0], values[1], values[2], values[3]}
	}
	width, height := all.number("width"), all.number("height")
	if width <= 0 || height <= 0 {
		return rectangle{0, 0, 300, 150}
	}
	return rectangle{0, 0, width, height}
}

// percentAxes are the lengths that may be written in percent, and what they are a share of: the
// view box's width (0), its height (1), or its diagonal over √2 (2), as SVG says. The stroke's
// lengths are left to the look, which reads them where the shape is drawn.
var percentAxes = map[string]int{
	"x": 0, "cx": 0, "x1": 0, "x2": 0, "width": 0, "rx": 0,
	"y": 1, "cy": 1, "y1": 1, "y2": 1, "height": 1, "ry": 1,
	"r": 2,
}

// geometryNames are the attributes that place and size an element: what shapeData and viewport
// read. Its lengths in percent are among them, with a path's data, a polygon's points and an inner
// svg's view box.
var geometryNames = append([]string{"d", "points", "viewBox"}, slices.Collect(maps.Keys(percentAxes))...)

// geometryIn is an element's geometry with its lengths in percent written as numbers, shares of
// a view box. Without such lengths it is the element's own attributes; with them, a map of its
// own of at most len(geometryNames) entries. Either way the element's attributes are only read,
// so a shape every use shares stays as written, and a use costs the same however many attributes
// its shape has.
func geometryIn(all attributes, box rectangle) attributes {
	if !hasPercentLength(all) {
		return all
	}
	sides := [3]float64{box.width, box.height, math.Hypot(box.width, box.height) / math.Sqrt2}
	geometry := make(attributes, len(geometryNames))
	for _, name := range geometryNames {
		value, found := all[name]
		if !found {
			continue
		}
		if axis, isLength := percentAxes[name]; isLength {
			value = resolvedPercent(value, sides[axis])
		}
		geometry[name] = value
	}
	return geometry
}

// hasPercentLength says whether any length that may be written in percent is.
func hasPercentLength(all attributes) bool {
	for name := range percentAxes {
		if strings.HasSuffix(strings.TrimSpace(all[name]), "%") {
			return true
		}
	}
	return false
}

// resolvedList is a list of lengths with those in percent written as numbers, shares of a side.
func resolvedList(lengths string, side float64) string {
	items := strings.FieldsFunc(lengths, isListSeparator)
	for index, item := range items {
		items[index] = resolvedPercent(item, side)
	}
	return strings.Join(items, " ")
}

// resolvedPercent is a length in percent written as a number, a share of a side. Any other
// length, or one that cannot be read, is kept as it was, for the reader to take or refuse.
func resolvedPercent(length string, side float64) string {
	share, isPercent := strings.CutSuffix(strings.TrimSpace(length), "%")
	number, found := decimal(share)
	if !isPercent || !found {
		return length
	}
	return strconv.FormatFloat(number/100*side, 'g', -1, 64)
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
