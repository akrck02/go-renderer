package draw2d

import "testing"

// largestUsefulPicture is the longest side the overlay keeps of a picture (opengl/overlay's
// maximumPictureSide): a larger one is scaled down, and a thin line in it with it.
const largestUsefulPicture = 2048

// The drawing guide says to change a stroke's size "when needed (a zoom)". Zoomed in on a plan,
// most of a path is off screen, but its picture is drawn whole, at the square of the zoom.
func TestAZoomedStrokeDrawsNoPictureLargerThanTheOverlayKeeps(test *testing.T) {
	test.Skip("hunter: List.Stroke draws the whole path into one picture of path size × scale × 2: a 100-unit square at 12 layout pixels a unit is a 2408-pixel picture, which the overlay scales down to 2048 (the 2-pixel line blurs) and which nearly fills the pictures' atlas; at 100 a unit it is 20 000 pixels a side, 1.6 GB, and the program dies (severity 2, 3 when zoomed far)")
	const units, pixelsPerUnit, lineWidth = 100, 12, 2
	var plan Path
	plan.MoveTo(0, 0)
	plan.LineTo(units, 0)
	plan.LineTo(units, units)
	plan.LineTo(0, units)
	plan.Close()
	var list List
	list.Stroke(&plan, 0, 0, pixelsPerUnit, lineWidth, Color{0, 0, 0, 1})
	if width, height := list.Commands[0].Picture.Size(); max(width, height) > largestUsefulPicture {
		test.Fatalf("the stroke's picture is %d × %d pixels", width, height)
	}
}
