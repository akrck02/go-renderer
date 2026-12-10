package svg

import (
	"cmp"
	"math"
	"math/bits"
	"slices"
	"unsafe"
)

// subRows is how many rows of samples each row of pixels is cut into: where an edge crosses each
// one is found exactly, so 16 of them smooth a nearly flat edge as well as a steep one.
const subRows = 16

// curveTolerance is, in pixels, how far the straight pieces a curve is cut into may stray from
// it. Pieces fall inside a curve, so a round dot loses a share of its area that grows with the
// tolerance over its radius: at a hundredth of a pixel, a dot a pixel across keeps 98% of it.
const curveTolerance = 0.01

// mostCurvePieces is how many straight pieces a curve is cut into at the most; each past the first
// is taken from the picture's allowance.
const mostCurvePieces = 256

// edge is a straight piece of an outline, in pixels.
type edge struct{ from, to point }

// edgeBytes is how much memory an edge holds.
const edgeBytes = int(unsafe.Sizeof(edge{}))

// top and bottom are the highest and the lowest of an edge's ends, y growing down.
func (piece edge) top() float64    { return min(piece.from.y, piece.to.y) }
func (piece edge) bottom() float64 { return max(piece.from.y, piece.to.y) }

// crossing is where an edge crosses a row of samples, and whether it goes down (+1) or up (-1).
type crossing struct {
	x         float64
	direction int
}

// area is a rectangle of whole pixels of a picture: left and top are the first columns and rows
// in it, right and bottom the first past it.
type area struct{ left, top, right, bottom int }

// reach is the area of a picture a shape's edges may cover, with a pixel to spare on each side
// for rounding: a shape is filled over it alone, so a small one costs a few pixels, not the whole
// picture.
func reach(edges []edge, width, height int) area {
	low, high := point{math.Inf(1), math.Inf(1)}, point{math.Inf(-1), math.Inf(-1)}
	for _, piece := range edges {
		for _, end := range [2]point{piece.from, piece.to} {
			if end.x < low.x {
				low.x = end.x
			}
			if end.x > high.x {
				high.x = end.x
			}
			if end.y < low.y {
				low.y = end.y
			}
			if end.y > high.y {
				high.y = end.y
			}
		}
	}
	left, right := pixelsBetween(low.x, high.x, width)
	top, bottom := pixelsBetween(low.y, high.y, height)
	return area{left, top, right, bottom}
}

// pixelsBetween are the first and the past-last pixels from 0 to size that hold low to high, a
// pixel to spare on each side; none, as first equal to past-last, when low is past high.
func pixelsBetween(low, high float64, size int) (first, pastLast int) {
	first = int(min(max(math.Floor(low)-1, 0), float64(size)))
	pastLast = int(min(max(math.Ceil(high)+1, 0), float64(size)))
	return first, max(first, pastLast)
}

// work is about how long filling edges over an area takes, with samples rows of samples to each
// row of pixels, from how many edges cross each row (acrossEachRow): each row of samples looks at
// the edges across it and sorts their crossings, n of them taking n times the bits of n, and each
// pixel of the area is cleared and laid. It is counted up to most and one past, no further, so it
// holds in an int on every machine.
func work(across []int, box area, samples, most int) int {
	total, count := float64(box.right-box.left)*float64(box.bottom-box.top), 0
	for _, change := range across[:box.bottom-box.top] {
		count += change
		total += float64(samples) * float64(count) * float64(bits.Len(uint(count)))
	}
	return int(min(total, float64(most)+1))
}

// acrossEachRow is, for each row of pixels of an area from the top, how many more edges cross it
// than cross the row above: edges join at the row of their top and leave past their bottom. It is
// counted in across, made longer as needed.
func acrossEachRow(edges []edge, box area, across []int) []int {
	rows := box.bottom - box.top + 1
	across = slices.Grow(across[:0], rows)[:rows]
	clear(across)
	for _, piece := range edges {
		low, high := max(piece.top(), float64(box.top)), min(piece.bottom(), float64(box.bottom))
		if low < high {
			across[int(math.Floor(low))-box.top]++
			across[int(math.Ceil(high))-box.top]--
		}
	}
	return across
}

// coverage is how much of each pixel of an area edges cover, from 0, row after row: in each row
// of samples, the edges' crossings are sorted along the row, and the spans between them that are
// inside, as the fill rule says, are added, each pixel by the part of it they cover. Where shapes
// overlap themselves it may pass 1. It is counted in covered, made longer as needed.
func coverage(edges []edge, box area, samples int, evenOdd bool, covered []float32) []float32 {
	width := box.right - box.left
	pixels := width * (box.bottom - box.top)
	covered = slices.Grow(covered[:0], pixels)[:pixels]
	clear(covered)
	// edges from the top down, so each row looks only at those it crosses: they join the row's
	// edges as it reaches their top, and leave it past their bottom
	slices.SortFunc(edges, func(one, other edge) int { return cmp.Compare(one.top(), other.top()) })
	// room for every edge to cross a row, made once: grown by append, a row that many edges cross
	// would allocate several times what it holds
	crossings := make([]crossing, 0, len(edges))
	first, next := 0, 0 // the edges across a row are edges[first:next], in place
	for row := box.top; row < box.bottom; row++ {
		line := covered[(row-box.top)*width : (row-box.top+1)*width]
		for next < len(edges) && edges[next].top() < float64(row+1) {
			next++
		}
		first = keepBelow(edges[:next], first, float64(row))
		for sample := range samples {
			crossings = crossingsAt(edges[first:next], float64(row)+(float64(sample)+0.5)/float64(samples), crossings[:0])
			addInside(span{line, box.left, 1 / float64(samples)}, crossings, evenOdd)
		}
	}
	return covered
}

// keepBelow moves the edges from first on that reach below y to the end of edges, in their order,
// and says where they start: those that end above it are done with.
func keepBelow(edges []edge, first int, y float64) int {
	kept := len(edges)
	for index := len(edges) - 1; index >= first; index-- {
		if edges[index].bottom() > y {
			kept--
			edges[kept] = edges[index]
		}
	}
	return kept
}

// crossingsAt are where edges cross the line y, sorted along it. An edge holds its upper end and
// not its lower one, so two edges meeting at a corner cross once, not twice. Where is worked out
// from the upper end, whichever way the edge goes, so an edge and its reverse cross at the same x
// and cancel out, however far their other end lies. One that is not a number goes first, as
// cmp.Compare orders it, so the winding stays as it was.
func crossingsAt(edges []edge, y float64, crossings []crossing) []crossing {
	for _, piece := range edges {
		if (piece.from.y <= y) == (piece.to.y <= y) {
			continue
		}
		upper, lower, direction := piece.from, piece.to, 1
		if lower.y < upper.y {
			upper, lower, direction = lower, upper, -1
		}
		along := (y - upper.y) / (lower.y - upper.y)
		crossings = append(crossings, crossing{upper.x + along*(lower.x-upper.x), direction})
	}
	slices.SortFunc(crossings, func(one, other crossing) int { return cmp.Compare(one.x, other.x) })
	return crossings
}

// span is a row of pixels of an area being covered: its pixels, the column of the picture the
// first is, and how much of a pixel one row of samples covers.
type span struct {
	pixels []float32
	left   int
	share  float64
}

// addInside adds a row of samples' spans that are inside to a row of pixels. Non-zero is inside
// where the edges crossed so far do not cancel out; even-odd where an odd number were crossed.
func addInside(line span, crossings []crossing, evenOdd bool) {
	winding := 0
	for index, each := range crossings[:max(len(crossings)-1, 0)] {
		winding += each.direction
		inside := winding != 0
		if evenOdd {
			inside = winding%2 != 0
		}
		if inside {
			line.add(each.x, crossings[index+1].x)
		}
	}
}

// add adds a span of a row of samples, from the column start to end of the picture, to the pixels
// under it: whole pixels by a sample's share, the pixels at its ends by the part of them it covers.
func (line span) add(start, end float64) {
	start, end = max(start, float64(line.left)), min(end, float64(line.left+len(line.pixels)))
	if !(start < end) { // written so, a span that is not a number is left out too
		return
	}
	first, last := int(start), int(end)
	pixels := line.pixels[first-line.left:]
	if first == last {
		pixels[0] += float32((end - start) * line.share)
		return
	}
	pixels[0] += float32((float64(first+1) - start) * line.share)
	for pixel := 1; pixel < last-first; pixel++ {
		pixels[pixel] += float32(line.share)
	}
	if last-first < len(pixels) {
		pixels[last-first] += float32((end - float64(last)) * line.share)
	}
}

// appendEdges cuts an outline into straight edges, each run closed, as a fill closes it, and adds
// them to edges. A point that
// is no number, as infinity less infinity is, is left out, and the outline runs straight on to the
// next point that is one: a curve with such a control point is a line to its end. A run starts at
// its first such point. No edge then holds one, so the rows that sort edges by their top see them
// all.
func appendEdges(edges []edge, steps []step, memory *allowance) []edge {
	var reached, runStart point
	started := false // whether the run has reached a point that is a number
	for _, piece := range steps {
		if piece.kind == moveStep {
			edges, reached, started = closeRun(edges, reached, runStart), runStart, false
		}
		switch {
		case !isNumber(piece.end()):
		case !started:
			reached, runStart, started = piece.end(), piece.end(), true
		case piece.kind == curveStep && isNumber(piece.points[0]) && isNumber(piece.points[1]):
			edges = appendCurve(edges, reached, piece.points, curveTolerance, memory, edgeBytes)
			reached = piece.points[2]
		case piece.kind != moveStep: // a line, a close back to the run's start, or a curve to its end
			edges = append(edges, edge{reached, piece.end()})
			reached = piece.end()
		}
	}
	return closeRun(edges, reached, runStart)
}

// grown makes room in a list for more things, at least doubling its room when it grows: growing a
// list then allocates about as much again as it holds, where append, which grows a long list by a
// quarter, allocates about five times as much.
func grown[Thing any](list []Thing, more int) []Thing {
	if len(list)+more <= cap(list) {
		return list
	}
	return slices.Grow(list, max(more, len(list)))
}

// isNumber says whether both of a point's coordinates are numbers.
func isNumber(at point) bool { return !math.IsNaN(at.x) && !math.IsNaN(at.y) }

// closeRun adds the edge back to a run's start, when the run did not end there.
func closeRun(edges []edge, reached, runStart point) []edge {
	if reached == runStart {
		return edges
	}
	return append(edges, edge{reached, runStart})
}

// appendCurve cuts a cubic curve from where the outline has reached into straight edges that stray
// from it by a tolerance at the most, and adds them to edges. How many it takes follows from how
// much the curve bends, its control points' second differences, as Wang's formula gives it for a
// cubic: √(3·2/8 · bend / tolerance). Pieces past the first are taken from the picture's allowance, each
// worth the bytes it adds: once it is spent, a curve is one straight edge.
func appendCurve(edges []edge, from point, controls [3]point, tolerance float64, memory *allowance, eachBytes int) []edge {
	bend := max(distance(subtract(add(from, controls[1]), controls[0]), controls[0]),
		distance(subtract(add(controls[0], controls[2]), controls[1]), controls[1]))
	// in floats: a bend past the largest number is infinite, which machines turn to ints differently
	wanted := int(min(max(math.Ceil(math.Sqrt(0.75*bend/tolerance)), 1), mostCurvePieces))
	pieces := 1 + memory.take(wanted-1, eachBytes)
	edges = grown(edges, pieces)
	previous := from
	for piece := 1; piece <= pieces; piece++ {
		next := bezier(from, controls, float64(piece)/float64(pieces))
		edges = append(edges, edge{previous, next})
		previous = next
	}
	return edges
}

// bezier is the point of a cubic curve so far along it, from 0 at its start to 1 at its end.
func bezier(from point, controls [3]point, along float64) point {
	rest := 1 - along
	weights := [4]float64{rest * rest * rest, 3 * rest * rest * along, 3 * rest * along * along, along * along * along}
	return point{
		weights[0]*from.x + weights[1]*controls[0].x + weights[2]*controls[1].x + weights[3]*controls[2].x,
		weights[0]*from.y + weights[1]*controls[0].y + weights[2]*controls[1].y + weights[3]*controls[2].y,
	}
}

func distance(one, other point) float64 { return math.Hypot(other.x-one.x, other.y-one.y) }
