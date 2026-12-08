package svg

import (
	"strings"

	"github.com/akrck02/go-renderer/draw2d"
)

// gradient is a gradient's stops, drawn as their average, or another gradient's it refers to.
type gradient struct {
	stops     []draw2d.Color
	reference string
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
