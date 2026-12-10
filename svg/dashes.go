package svg

import "math"

// dashed cuts runs into their dashes: open runs for the dashes, nothing for the gaps. Each run
// starts the dashes again, at the offset, as SVG starts them again on each part of a path. Each cut
// starts a dash, stroked by a polygon of its own, so it takes pieceBytes from the picture's
// allowance: no picture shows millions of dashes, but lines far longer than the picture would ask
// for them. Once it is spent, the rest of a run stays as it falls, all dash or all gap.
func dashed(runs []run, dashes []float64, offset float64, memory *allowance) []run {
	var pieces []run
	for _, each := range runs {
		along := each.points
		if each.closed {
			along = append(along[:len(along):len(along)], along[0])
		}
		pieces = appendDashes(pieces, along, newDashWalk(dashes, offset), memory)
	}
	return pieces
}

// dashWalk is where a walk along a line is in its dashes: which one, how much of it is left, and
// whether it is a dash or a gap.
type dashWalk struct {
	dashes []float64
	index  int
	left   float64
	on     bool
}

// newDashWalk starts at the offset into the dashes; a negative offset counts back from the end.
func newDashWalk(dashes []float64, offset float64) dashWalk {
	total := patternLength(dashes)
	offset = math.Mod(offset, total)
	if offset < 0 {
		offset += total
	}
	walk := dashWalk{dashes: dashes, left: dashes[0], on: true}
	for offset > 0 {
		step := min(offset, walk.left)
		walk.left, offset = walk.left-step, offset-step
		if walk.left == 0 {
			walk.next()
		}
	}
	return walk
}

// next moves on to the next dash or gap.
func (walk *dashWalk) next() {
	walk.index = (walk.index + 1) % len(walk.dashes)
	walk.left, walk.on = walk.dashes[walk.index], !walk.on
}

// appendDashes walks a line of points, adding its dashes to pieces as runs of their own, as long as
// the allowance gives for each cut.
func appendDashes(pieces []run, points []point, walk dashWalk, cuts *allowance) []run {
	var current []point
	if walk.on {
		current = []point{points[0]}
	}
	for index := 1; index < len(points); index++ {
		from, to := points[index-1], points[index]
		length, done := distance(from, to), 0.0
		for length-done > walk.left && cuts.take(1, pieceBytes) == 1 {
			done += walk.left
			at := add(from, scaled(direction(from, to), done))
			if walk.on {
				pieces = append(grown(pieces, 1), run{points: append(current, at)})
				current = nil
			} else {
				current = []point{at}
			}
			walk.next()
		}
		walk.left -= length - done
		if walk.on {
			current = append(current, to)
		}
	}
	if walk.on && len(current) > 1 {
		pieces = append(grown(pieces, 1), run{points: current})
	}
	return pieces
}

// patternLength is how long the dashes and gaps are, one after the other.
func patternLength(dashes []float64) float64 {
	total := 0.0
	for _, each := range dashes {
		total += each
	}
	return total
}
