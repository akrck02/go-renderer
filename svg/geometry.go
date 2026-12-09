package svg

import (
	"math"
	"slices"
)

// runsOf cuts an outline into its runs of straight pieces: curves cut within a tolerance, in the
// outline's units, and a point repeated in a row kept once. Each piece a curve adds is stroked by
// a polygon of its own, so it is worth pieceCorners points of the allowance. Past
// mostStrokedPieces pieces, the rest of the outline is left out, as stroking it would hold gigabytes.
func runsOf(steps []step, tolerance float64, points *allowance) []run {
	var runs []run
	var current run
	drew := false // a move alone draws nothing; a line or a close, even of no length, draws a dot
	keep := func() {
		if drew && len(current.points) > 0 {
			runs = append(runs, current)
		}
		current, drew = run{}, false
	}
	reached, pieces := point{}, 0 // where the outline is, and how many pieces it has
	for _, piece := range steps {
		if pieces >= mostStrokedPieces {
			break
		}
		switch piece.kind {
		case moveStep:
			keep()
			current.points = []point{piece.points[0]}
		case curveStep:
			drew = true
			cut := curveEdges(reached, piece.points, tolerance, points, pieceCorners)
			for _, each := range cut {
				current.points = appendPoint(current.points, each.to)
			}
			pieces += len(cut)
		case lineStep:
			drew, pieces = true, pieces+1
			current.points = appendPoint(current.points, piece.points[0])
		case closeStep:
			drew, pieces = true, pieces+1
			start := current.close()
			keep()
			current.points = []point{start} // what follows a close starts where the run did
		}
		reached = piece.end()
	}
	keep()
	return runs
}

// close closes a run back to its start, which it gives: a last point that is its first is kept
// once.
func (stretch *run) close() point {
	stretch.closed = true
	if count := len(stretch.points); count > 1 && stretch.points[count-1] == stretch.points[0] {
		stretch.points = stretch.points[:count-1]
	}
	return stretch.points[0]
}

// appendPoint adds a point to a run, unless it is the one before again.
func appendPoint(points []point, next point) []point {
	if len(points) > 0 && points[len(points)-1] == next {
		return points
	}
	return append(points, next)
}

// appendCircle adds to a polygon's points a polygon close to a circle.
func appendCircle(points []point, centre point, radius float64) []point {
	for side := range roundSides {
		angle := 2 * math.Pi * float64(side) / roundSides
		points = append(points, point{centre.x + radius*math.Cos(angle), centre.y + radius*math.Sin(angle)})
	}
	return points
}

// appendPolygon adds a polygon to an outline as a closed run, going round clockwise as the screen
// shows it (its signed area positive, y growing down): one going the other way is turned round
// first, in place.
func appendPolygon(outline []step, polygon []point) []step {
	area := 0.0
	for index, at := range polygon {
		next := polygon[(index+1)%len(polygon)]
		area += at.x*next.y - next.x*at.y
	}
	if area < 0 {
		slices.Reverse(polygon)
	}
	outline = append(outline, step{kind: moveStep, points: [3]point{polygon[0]}})
	for _, at := range polygon[1:] {
		outline = append(outline, step{kind: lineStep, points: [3]point{at}})
	}
	return append(outline, step{kind: closeStep, points: [3]point{polygon[0]}})
}

// meeting is where two lines cross, each through a point along a direction; none when parallel.
func meeting(first, firstDirection, second, secondDirection point) (point, bool) {
	across := firstDirection.x*secondDirection.y - firstDirection.y*secondDirection.x
	if math.Abs(across) < 1e-12 {
		return point{}, false
	}
	gap := subtract(second, first)
	along := (gap.x*secondDirection.y - gap.y*secondDirection.x) / across
	return add(first, scaled(firstDirection, along)), true
}

// direction is the unit vector from one point towards another.
func direction(from, to point) point {
	length := distance(from, to)
	if length == 0 {
		return point{}
	}
	return point{(to.x - from.x) / length, (to.y - from.y) / length}
}

// normal is the unit vector square to the way from one point to another.
func normal(from, to point) point {
	along := direction(from, to)
	return point{-along.y, along.x}
}

func add(one, other point) point            { return point{one.x + other.x, one.y + other.y} }
func subtract(one, other point) point       { return point{one.x - other.x, one.y - other.y} }
func scaled(vector point, by float64) point { return point{vector.x * by, vector.y * by} }
