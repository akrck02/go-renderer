package svg

import (
	"math"
	"slices"
)

// roundSides is how many sides the polygon standing for a round cap or join has: enough to look
// round at the sizes icons are drawn.
const roundSides = 24

// roundJoinTolerance is, in pixels, how far a bevel may fall inside a round join's circle and be
// drawn instead: a curve cut into pieces turns a little at each, and a 24-sided polygon at every
// one of them is most of a stroked icon's cost.
const roundJoinTolerance = 0.01

// minimumDashPattern is, in pixels, the shortest dashes and gaps worth cutting a stroke into:
// shorter ones blur into the whole line, which is drawn instead of thousands of specks.
const minimumDashPattern = 0.5

// pieceCorners is how many corners the polygon a straight piece of a stroke paints has at the
// most: its four, and three for the join at its end. pieceBytes is what its edges, one for each
// corner, take from the picture's allowance when the piece is not one read but added: a curve's
// piece past its first, or a dash.
const (
	pieceCorners = 7
	pieceBytes   = pieceCorners * edgeBytes
)

// pen is how a stroke is drawn, in the units of the shape it strokes: half its width, its caps
// and joins, how many pixels a unit becomes at the most, for the tolerances in pixels, and where
// the shape is placed in the picture, where its polygons are put as edges.
type pen struct {
	half          float64
	cap           lineCap
	join          lineJoin
	miterLimit    float64
	dashes        []float64 // a dashed stroke's dashes and gaps; none for a whole one
	dashOffset    float64
	pixelsPerUnit float64
	memory        *allowance // the bytes of edges the picture may still make
	placement     transform
}

// run is one stretch of an outline, cut into straight pieces: its points, and whether it is
// closed back to its start.
type run struct {
	points []point
	closed bool
}

// strokeEdges adds to edges the area a stroke paints, placed in pixels, to fill by the non-zero
// rule: a polygon along each straight piece, holding the join at its end, a polygon for each cap
// and each round join. Each is turned the same way round, so where they overlap they add up
// instead of cancelling out. What it adds to the pieces read is taken from the pen's allowance.
func strokeEdges(steps []step, drawn pen, edges []edge) []edge {
	runs := runsOf(steps, curveTolerance/drawn.pixelsPerUnit, drawn.memory)
	if drawn.dashes != nil && patternLength(drawn.dashes)*drawn.pixelsPerUnit >= minimumDashPattern {
		runs = dashed(runs, drawn.dashes, drawn.dashOffset, drawn.memory)
	}
	edges = grown(edges, drawn.room(runs))
	for _, each := range runs {
		edges = drawn.stretch(edges, each)
	}
	return edges
}

// room is how many edges stroking runs makes at the most: a polygon of up to pieceCorners corners
// for each straight piece, and the caps and round joins the allowance still gives. A stroke makes
// its room once, where growing a list of millions of edges would copy it.
func (drawn pen) room(runs []run) int {
	corners, extra := 0, 0
	for _, stretched := range runs {
		count := len(stretched.points)
		switch {
		case count == 1:
			extra += drawn.capCorners()
		case stretched.closed:
			corners += pieceCorners * count
		default:
			corners += pieceCorners * (count - 1)
			extra += 2 * drawn.capCorners()
		}
		extra += roundSides * drawn.roundJoins(stretched)
	}
	return corners + min(extra, drawn.memory.left/edgeBytes)
}

// capCorners is how many corners the polygon of one of the pen's caps has.
func (drawn pen) capCorners() int {
	return [...]int{buttCap: 0, roundCap: roundSides, squareCap: 4}[drawn.cap]
}

// roundJoins is how many of a run's joins would be circles of their own.
func (drawn pen) roundJoins(stretched run) int {
	points, count, joins := stretched.points, len(stretched.points), 0
	for index, at := range points {
		if count < 2 || !stretched.closed && (index == 0 || index == count-1) {
			continue // an open run's ends are capped, not joined
		}
		before, after := points[(index+count-1)%count], points[(index+1)%count]
		if drawn.rounds(direction(before, at), direction(at, after)) {
			joins++
		}
	}
	return joins
}

// stretch adds the polygons of one run's stroke to edges.
func (drawn pen) stretch(edges []edge, stretched run) []edge {
	points := stretched.points
	if len(points) == 1 {
		return drawn.dot(edges, points[0])
	}
	last := len(points) - 1
	for index := 1; index < last; index++ {
		edges = drawn.piece(edges, points[index-1], points[index], points[index+1], true)
	}
	if stretched.closed { // two points closed go there and back: joined at both ends, never capped
		edges = drawn.piece(edges, points[last-1], points[last], points[0], true)
		return drawn.piece(edges, points[last], points[0], points[1], true)
	}
	edges = drawn.piece(edges, points[last-1], points[last], point{}, false)
	edges = drawn.end(edges, points[1], points[0])
	return drawn.end(edges, points[last-1], points[last])
}

// piece adds the polygon a straight piece paints, as wide as the stroke along it. When the run
// turns at its end, the join on the outside of the turn is part of the same polygon, which halves
// how many polygons a curve cut into many pieces paints; a round join is a polygon of its own.
func (drawn pen) piece(edges []edge, from, to, after point, turns bool) []edge {
	var corners [pieceCorners]point
	side := scaled(normal(from, to), drawn.half)
	polygon := append(corners[:0], add(from, side), add(to, side))
	if turns {
		var round bool
		polygon, round = drawn.corner(polygon, from, to, after)
		if round {
			edges = drawn.roundJoin(edges, to)
		}
	}
	polygon = append(polygon, subtract(to, side), subtract(from, side))
	return drawn.appendPolygon(edges, polygon)
}

// corner adds to a piece's polygon, between the two corners at its end, the join where the run
// turns there: the outer corners of the next piece and, for a miter, its tip. A round join that a
// bevel cannot stand for is left to roundJoin, and told so.
func (drawn pen) corner(polygon []point, before, at, after point) ([]point, bool) {
	into, out := direction(before, at), direction(at, after)
	turn := into.x*out.y - into.y*out.x
	if math.Abs(turn) < 1e-9 && into.x*out.x+into.y*out.y > 0 {
		return polygon, false // straight on: no corner
	}
	if drawn.rounds(into, out) && drawn.allowed(roundSides) {
		return polygon, true
	}
	outer := -math.Copysign(1, turn) // the side of the turn's outside
	first := add(at, scaled(normal(before, at), drawn.half*outer))
	second := add(at, scaled(normal(at, after), drawn.half*outer))
	tip, found := meeting(first, into, second, out)
	mitred := drawn.join == miterJoin && math.Abs(turn) >= 1e-9 && found &&
		distance(at, tip) <= drawn.miterLimit*drawn.half // past the limit a miter is cut off, as SVG says
	if outer < 0 { // the outside is past the piece's far corner: go round the join from the middle
		polygon = append(polygon, at, second)
		if mitred {
			polygon = append(polygon, tip)
		}
		return polygon, false
	}
	if mitred {
		polygon = append(polygon, tip)
	}
	return append(polygon, second, at), false
}

// allowed says whether the picture's allowance still gives the edges of a polygon of some corners,
// a round join or a cap, and takes them; once it is spent, joins are bevels and caps are butts.
func (drawn pen) allowed(corners int) bool { return drawn.memory.take(1, corners*edgeBytes) == 1 }

// roundJoin adds the circle a round join paints.
func (drawn pen) roundJoin(edges []edge, at point) []edge {
	var corners [roundSides]point
	return drawn.appendPolygon(edges, appendCircle(corners[:0], at, drawn.half))
}

// end adds the cap at a run's end, coming from the point before it.
func (drawn pen) end(edges []edge, before, at point) []edge {
	switch {
	case drawn.cap == roundCap && drawn.allowed(roundSides):
		return drawn.roundJoin(edges, at)
	case drawn.cap == squareCap && drawn.allowed(pieceCorners):
		ahead := scaled(direction(before, at), drawn.half)
		return drawn.piece(edges, at, add(at, ahead), point{}, false)
	}
	return edges
}

// dot adds what a run of one point paints: nothing, unless its caps give it a shape.
func (drawn pen) dot(edges []edge, at point) []edge {
	switch {
	case drawn.cap == roundCap && drawn.allowed(roundSides):
		return drawn.roundJoin(edges, at)
	case drawn.cap == squareCap && drawn.allowed(pieceCorners):
		return drawn.appendPolygon(edges, []point{{at.x - drawn.half, at.y - drawn.half}, {at.x + drawn.half, at.y - drawn.half},
			{at.x + drawn.half, at.y + drawn.half}, {at.x - drawn.half, at.y + drawn.half}})
	}
	return edges
}

// rounds says whether a run turning from one direction into another is joined by a circle of its
// own, as a round join is where a bevel falls too far inside it.
func (drawn pen) rounds(into, out point) bool {
	return drawn.join == roundJoin && drawn.bevelMiss(into, out)*drawn.pixelsPerUnit >= roundJoinTolerance
}

// bevelMiss is how far a bevel across a turn falls inside the round join's circle:
// the half width less the bevel's distance from the corner, which is half × cos(turn / 2).
func (drawn pen) bevelMiss(into, out point) float64 {
	cosine := into.x*out.x + into.y*out.y
	return drawn.half * (1 - math.Sqrt(max(0, (1+cosine)/2)))
}

// appendPolygon adds a polygon to edges as a closed run, placed in pixels and going round
// clockwise as the screen shows it (its signed area positive, y growing down): one going the other
// way is turned round first, in place. Each polygon is cut into edges as it is made, as a fill's
// outline is, so a stroke of many pieces never holds them all as steps.
func (drawn pen) appendPolygon(edges []edge, polygon []point) []edge {
	area := 0.0
	for index, at := range polygon {
		next := polygon[(index+1)%len(polygon)]
		area += at.x*next.y - next.x*at.y
	}
	if area < 0 {
		slices.Reverse(polygon)
	}
	var room [roundSides + 2]step // the most a polygon takes: a circle's move, lines and close
	outline := append(room[:0], step{kind: moveStep, points: [3]point{polygon[0]}})
	for _, at := range polygon[1:] {
		outline = append(outline, step{kind: lineStep, points: [3]point{at}})
	}
	outline = append(outline, step{kind: closeStep, points: [3]point{polygon[0]}})
	return appendEdges(edges, drawn.placement.placed(outline), drawn.memory)
}
