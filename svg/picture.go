package svg

import (
	"image"
	"math"

	"github.com/akrck02/go-renderer/draw2d"
)

// Picture draws the drawing into a picture of a size in pixels, in its own colours. Its view box
// is scaled to fit and centred, as SVG draws a picture by default. It is drawn anew on each call:
// keep the picture for as long as the size stays. A side of zero or less gives an empty picture.
// A document that asks for more than the picture's budget is drawn more plainly, as budget says.
func (drawing *Drawing) Picture(width, height int) *draw2d.Image {
	if width <= 0 || height <= 0 {
		// a size worked out by a layout can come out below zero (a window made very small): no
		// pixels, as a side of zero gives, where making them panicked
		return draw2d.NewBlankImage(max(width, 0), max(height, 0))
	}
	canvas := newCanvas(width, height)
	if drawing.viewBox.width == 0 || drawing.viewBox.height == 0 {
		return draw2d.NewImage(canvas.straight()) // a view box of no size turns the drawing off
	}
	toPixels := drawing.fitting(width, height)
	left := &budget{edges: mostEdges, work: workAllowed(width, height)}
	var outline []step // a shape's outline placed, and its edges: used again by each shape
	var edges []edge
	for _, each := range drawing.shapes {
		placement := toPixels.then(each.placement)
		if each.fill.visible() {
			outline = placement.placed(append(outline[:0], each.steps...))
			// an edge for each step, and one closing the last run: room made once, but for curves
			edges = appendEdges(grown(edges[:0], len(outline)+1), outline, left)
			canvas.paint(edges, each.evenOdd, each.fill.colour, left)
		}
		if each.stroke.visible() && each.strokeWidth > 0 {
			drawn := pen{half: each.strokeWidth / 2, cap: each.cap, join: each.join, miterLimit: each.miterLimit,
				dashes: each.dashes, dashOffset: each.dashOffset, pixelsPerUnit: placement.largestStretch(),
				left: left, placement: placement}
			edges = strokeEdges(each.steps, drawn, edges[:0])
			canvas.paint(edges, false, each.stroke.colour, left)
		}
	}
	return draw2d.NewImage(canvas.straight())
}

// budget is what drawing one picture may still make and do, so that no document, however it is
// written, makes a picture take more than a fixed memory and time. An icon spends a small part
// of it. Every shape draws from the same budget, so a document of many shapes cannot multiply it.
//
//   - edges: how many edges drawing may make beyond one for each step read, which reading
//     bounds (largestStepCount). A curve's pieces past its first take one each in a fill, and
//     pieceCorners each in a stroke, as do a dash and a square cap; a round join or cap takes
//     roundSides. Once it runs short, curves are cut into fewer pieces, down to straight lines;
//     the rest of a dashed line stays as it falls, all dash or all gap; round joins are bevels
//     and caps are butts. No stroke is ever cut short.
//   - work: how long filling may take, as work counts it. A shape that would take more than is
//     left is filled with one row of samples to each row of pixels, its edges unsmoothed down
//     them; one that would take more than that is left out.
type budget struct{ edges, work int }

// takeEdges takes from the budget up to wanted things that make each edges apiece, and says how
// many it took.
func (left *budget) takeEdges(wanted, each int) int {
	taken := min(max(wanted, 0), left.edges/each)
	left.edges -= taken * each
	return taken
}

// mostEdges is the edges a picture's budget starts with: 8 MiB of them.
const mostEdges = 8 << 20 / edgeBytes

// mostWorkPerPixel and mostWorkPerPicture are the work a picture's budget starts with, for each
// of its pixels and on top: a second or two at 1,024 pixels a side, so no document makes a
// picture take longer than a fixed time for each of its pixels.
const (
	mostWorkPerPixel   = 128
	mostWorkPerPicture = 1 << 24
)

// workAllowed is the work a picture of a size may take: as much as a 32-bit int holds at the most,
// which pictures past about 4,000 pixels a side reach.
func workAllowed(width, height int) int {
	return int(min(float64(width)*float64(height)*mostWorkPerPixel+mostWorkPerPicture, math.MaxInt32))
}

// paint lays a colour over the canvas where edges cover it, as finely as the budget's work still
// pays for.
func (painted *canvas) paint(edges []edge, evenOdd bool, colour draw2d.Color, left *budget) {
	box := reach(edges, painted.width, painted.height)
	painted.across = acrossEachRow(edges, box, painted.across)
	for _, samples := range [2]int{subRows, 1} {
		if cost := work(painted.across, box, samples, left.work); cost <= left.work {
			left.work -= cost
			painted.covered = coverage(edges, box, samples, evenOdd, painted.covered)
			painted.lay(painted.covered, box, colour)
			return
		}
	}
}

// fitting is the transform from the view box to a picture's pixels: scaled to fit, centred.
func (drawing *Drawing) fitting(width, height int) transform {
	return fitted(drawing.viewBox, float64(width), float64(height))
}

// fitted is the transform from a view box to an area of a width and height at the origin: scaled
// to fit, centred, as SVG fits a view box when told nothing else.
func fitted(box rectangle, width, height float64) transform {
	scale := min(width/box.width, height/box.height)
	left := (width-box.width*scale)/2 - box.x*scale
	top := (height-box.height*scale)/2 - box.y*scale
	return transform{scale, 0, 0, scale, left, top}
}

// canvas is a picture being painted: its colours premultiplied by their opacity, as laying one
// colour over another wants them.
type canvas struct {
	width, height int
	colours       []float32 // red, green, blue and opacity of each pixel
	// what painting a shape works out, kept for the next shape to use again
	covered []float32 // coverage
	across  []int     // acrossEachRow
}

func newCanvas(width, height int) *canvas {
	return &canvas{width: width, height: height, colours: make([]float32, width*height*4)}
}

// lay paints a colour over an area of the canvas where a coverage of it says, as much as it says,
// up to all of it.
func (painted *canvas) lay(covered []float32, box area, colour draw2d.Color) {
	width := box.right - box.left
	for index, amount := range covered {
		opacity := min(amount, 1) * colour[3]
		if opacity == 0 {
			continue
		}
		pixel := (box.top+index/width)*painted.width + box.left + index%width
		at := painted.colours[pixel*4 : pixel*4+4]
		for channel := range 3 {
			at[channel] = colour[channel]*opacity + at[channel]*(1-opacity)
		}
		at[3] = opacity + at[3]*(1-opacity)
	}
}

// straight is the canvas as a picture of straight colours, as draw2d keeps them.
func (painted *canvas) straight() *image.NRGBA {
	picture := image.NewNRGBA(image.Rect(0, 0, painted.width, painted.height))
	for pixel := range painted.width * painted.height {
		at := painted.colours[pixel*4 : pixel*4+4]
		if at[3] == 0 {
			continue
		}
		for channel := range 3 {
			picture.Pix[pixel*4+channel] = toByte(at[channel] / at[3])
		}
		picture.Pix[pixel*4+3] = toByte(at[3])
	}
	return picture
}

// toByte is a part of a colour, from 0 to 1, as a byte, rounded.
func toByte(value float32) uint8 { return uint8(min(max(value, 0), 1)*255 + 0.5) }
