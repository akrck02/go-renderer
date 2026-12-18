package draw2d

import "testing"

// alphaAt is a stroke picture's coverage at a pixel.
func alphaAt(picture *Image, x, y int) uint8 {
	return picture.Pixels.NRGBAAt(x, y).A
}

func TestAStrokeCoversItsLineAndNotAroundIt(test *testing.T) {
	var path Path
	path.MoveTo(0, 0)
	path.LineTo(10, 0)
	var list List
	list.Stroke(&path, 100, 50, 1, 2, Color{0, 0, 0, 1})
	if len(list.Commands) != 1 || list.Commands[0].Kind != ImageKind {
		test.Fatalf("a stroke draws %v", list.Commands)
	}
	command := list.Commands[0]
	if command.Area != (Rectangle{X: 98, Y: 48, Width: 14, Height: 4}) {
		test.Fatalf("the stroke covers %v", command.Area)
	}
	picture := command.Picture
	middleX, lineY := 2*7, 2*2 // the line's middle, in the picture's pixels (two per layout pixel)
	if alphaAt(picture, middleX, lineY) != 255 {
		test.Fatal("the stroke does not cover its line")
	}
	if alphaAt(picture, middleX, 0) != 0 {
		test.Fatal("the stroke covers more than its width")
	}
}

func TestAStrokeIsDrawnAgainOnlyWhenItsSizeChanges(test *testing.T) {
	var path Path
	path.Circle(10, 10, 10)
	var list List
	list.Stroke(&path, 0, 0, 1, 1.5, Color{0, 0, 0, 1})
	first := list.Commands[0].Picture
	list.Reset()
	list.Stroke(&path, 40, 40, 1, 1.5, Color{1, 0, 0, 1}) // moved and tinted: the same picture
	if list.Commands[0].Picture != first {
		test.Fatal("a stroke moved draws its picture again")
	}
	list.Reset()
	list.Stroke(&path, 0, 0, 2, 1.5, Color{0, 0, 0, 1})
	if list.Commands[0].Picture == first {
		test.Fatal("a stroke scaled keeps the picture of its old size")
	}
}

func TestACurveEndsWhereItIsAimed(test *testing.T) {
	var path Path
	path.MoveTo(0, 0)
	path.CurveTo(0, 10, 10, 10, 10, 0)
	if end := path.last(); end != (Point{10, 0}) {
		test.Fatalf("the curve ends at %v", end)
	}
	if bounds := path.Bounds(); bounds.Height <= 5 || bounds.Height >= 10 {
		test.Fatalf("the curve bulges %v down, not between its ends and its handles", bounds.Height)
	}
}

func TestARoundedRectangleKeepsToItsSides(test *testing.T) {
	var path Path
	path.RoundedRectangle(10, 20, 100, 40, 8)
	if bounds := path.Bounds(); bounds != (Rectangle{X: 10, Y: 20, Width: 100, Height: 40}) {
		test.Fatalf("the rectangle's line spans %v", bounds)
	}
}

// A radius larger than half a side is made half of it, whichever side is the shorter: a pill,
// wide or tall, keeps to its rectangle.
func TestARoundedRectangleWithTooLargeARadiusKeepsToItsSides(test *testing.T) {
	for _, side := range []struct{ width, height float32 }{{100, 10}, {10, 100}} {
		var path Path
		path.RoundedRectangle(0, 0, side.width, side.height, 20)
		if bounds := path.Bounds(); bounds != (Rectangle{Width: side.width, Height: side.height}) {
			test.Errorf("a %g × %g rectangle with a radius of 20 spans %v", side.width, side.height, bounds)
		}
	}
}

func TestDrawingAStrokeKeptAllocatesNothing(test *testing.T) {
	var path Path
	path.Circle(10, 10, 10)
	var list List
	list.Stroke(&path, 0, 0, 1, 1.5, Color{0, 0, 0, 1})
	allocations := testing.AllocsPerRun(100, func() {
		list.Reset()
		list.Stroke(&path, 0, 0, 1, 1.5, Color{0, 0, 0, 1})
	})
	if allocations != 0 {
		test.Fatalf("drawing a stroke kept allocates %v times", allocations)
	}
}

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

// A program often moves to a place and then adds a whole Circle, which starts a run of its own, or
// moves twice. A move with nothing drawn from it draws nothing, as in SVG and a canvas: the line
// from (10, 10) to (20, 10) covers as much with a lone move to (0, 0) before it as without.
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

// A line with no width draws nothing at all.
func TestAStrokeOfZeroWidthAddsNoCommand(test *testing.T) {
	path := &Path{}
	path.MoveTo(0, 0)
	path.LineTo(100, 0)
	list := &List{}
	list.Stroke(path, 0, 0, 1, 0, Color{255, 255, 255, 255})
	if len(list.Commands) != 0 {
		test.Fatalf("a stroke zero pixels wide added %d commands", len(list.Commands))
	}
}

// largestUsefulPicture is the longest side the overlay keeps of a picture (overlay's
// maximumPictureSide): a larger one is scaled down, and a thin line in it with it.
const largestUsefulPicture = 2048

// Around the cap, rounding must never push a stroke's picture one pixel past what the overlay keeps.
func TestAStrokeNearTheCapNeverPassesTheLargestPicture(test *testing.T) {
	for length := float32(1015); length < 1030; length += 1.37 {
		for _, width := range []float32{0.3, 1, 7.3} {
			path := &Path{}
			path.MoveTo(0, 0)
			path.LineTo(length, length/3)
			picture := path.strokePicture(path.Bounds(), strokeSize{scale: 1, width: width})
			if side := max(picture.Pixels.Rect.Dx(), picture.Pixels.Rect.Dy()); side > largestUsefulPicture {
				test.Fatalf("a line %v long and %v wide made a picture %d pixels long", length, width, side)
			}
		}
	}
}

// A hairline zoomed past the cap still shows: its picture is at least a pixel wide.
func TestAHairlinePastTheCapStillCoversItsPixels(test *testing.T) {
	path := &Path{}
	path.MoveTo(0, 0)
	path.LineTo(5000, 0)
	picture := path.strokePicture(path.Bounds(), strokeSize{scale: 1, width: 0.2})
	if alpha := alphaAt(picture, picture.Pixels.Rect.Dx()/2, 0); alpha == 0 {
		test.Fatal("a hairline drawn past the cap left its middle pixel empty")
	}
}

// The drawing guide says to change a stroke's size "when needed (a zoom)". Zoomed in on a plan,
// most of a path is off screen, but its picture is drawn whole, at the square of the zoom: it
// stays within what the overlay keeps, and a line zoomed far is drawn soft but still drawn.
func TestAZoomedStrokeKeepsItsPictureWithinWhatTheOverlayKeeps(test *testing.T) {
	const units, lineWidth = 100, 2
	var plan, line Path
	plan.MoveTo(0, 0)
	plan.LineTo(units, 0)
	plan.LineTo(units, units)
	plan.LineTo(0, units)
	plan.Close()
	line.MoveTo(0, 0)
	line.LineTo(units, 0)
	for _, zoom := range []struct {
		name          string
		path          *Path
		pixelsPerUnit float32
		middleDrawn   bool
	}{{"a plan zoomed in", &plan, 12, false}, {"a line zoomed far", &line, 100, true}} {
		var list List
		list.Stroke(zoom.path, 0, 0, zoom.pixelsPerUnit, lineWidth, Color{0, 0, 0, 1})
		picture := list.Commands[0].Picture
		if width, height := picture.Size(); max(width, height) > largestUsefulPicture {
			test.Errorf("%s: the stroke's picture is %d × %d pixels", zoom.name, width, height)
		}
		if zoom.middleDrawn && alphaAt(picture, picture.Pixels.Rect.Dx()/2, picture.Pixels.Rect.Dy()/2) == 0 {
			test.Errorf("%s: the middle of the line is not drawn", zoom.name)
		}
	}
}
