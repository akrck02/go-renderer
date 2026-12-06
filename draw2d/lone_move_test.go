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

// A lone move is left out of the path's bounds too, so the stroke's picture does not stretch to
// hold a place nothing is drawn at; a path of lone moves alone draws nothing.
func TestAMoveWithNothingDrawnFromItIsOutsideTheBounds(test *testing.T) {
	var path Path
	path.MoveTo(-100, -100)
	path.Circle(50, 50, 10)
	if bounds := path.Bounds(); bounds.X != 40 || bounds.Y != 40 {
		test.Errorf("the bounds start at %v, %v, want the circle's 40, 40", bounds.X, bounds.Y)
	}
	var moves Path
	moves.MoveTo(1, 1)
	moves.MoveTo(5, 5)
	var list List
	if list.Stroke(&moves, 0, 0, 1, 2, Color{1, 1, 1, 1}); len(list.Commands) != 0 {
		test.Errorf("a path of moves alone drew %d commands", len(list.Commands))
	}
}
