package draw2d

import "testing"

// Hunter q, round 117: the drawing guide says a Path is "a line of straight pieces and curves",
// built with MoveTo, LineTo, CurveTo and Close. A program often moves to a place and then adds a
// whole Circle or RoundedRectangle, which starts a run of its own, or moves twice; the first move
// then leaves a run of a single point, with no piece in it.

// strokeCoverage strokes a path and adds up its mask's opacity: how much of the mask the line
// covers.
func strokeCoverage(path *Path) int {
	var list List
	list.Stroke(path, 0, 0, 4, 2, Color{1, 1, 1, 1})
	total := 0
	for index := 3; index < len(list.Commands[0].Picture.Pixels.Pix); index += 4 {
		total += int(list.Commands[0].Picture.Pixels.Pix[index])
	}
	return total
}

// A move with nothing drawn from it draws nothing, as in SVG and a canvas: the line from (10, 10)
// to (20, 10) covers as much with a lone move to (0, 0) before it as without.
func TestAMoveWithNothingDrawnFromItDrawsNothing(test *testing.T) {
	test.Skip("hunter: a run of a single point (a MoveTo followed by another MoveTo, a Circle or a RoundedRectangle) is stroked as a dot of the line's width, where SVG and a canvas draw nothing for a move alone (severity 2, pre-existing)")
	var alone, withMove Path
	alone.MoveTo(10, 10)
	alone.LineTo(20, 10)
	withMove.MoveTo(0, 0)
	withMove.MoveTo(10, 10)
	withMove.LineTo(20, 10)
	if line, both := strokeCoverage(&alone), strokeCoverage(&withMove); both != line {
		test.Errorf("the line covers %d alone and %d after a lone move: the move drew a dot", line, both)
	}
}
