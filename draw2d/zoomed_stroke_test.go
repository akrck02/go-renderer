package draw2d

import "testing"

// largestUsefulPicture is the longest side the overlay keeps of a picture (opengl/overlay's
// maximumPictureSide): a larger one is scaled down, and a thin line in it with it.
const largestUsefulPicture = 2048

// The drawing guide says to change a stroke's size "when needed (a zoom)". Zoomed in on a plan,
// most of a path is off screen, but its picture is drawn whole, at the square of the zoom.
func TestAZoomedStrokeDrawsNoPictureLargerThanTheOverlayKeeps(test *testing.T) {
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

// Zoomed far (100 layout pixels a unit), the line is drawn soft but still drawn, in a picture the
// overlay keeps whole, not one of gigabytes.
func TestAStrokeZoomedFarStillShowsItsLine(test *testing.T) {
	const units, pixelsPerUnit, lineWidth = 100, 100, 2
	var plan Path
	plan.MoveTo(0, 0)
	plan.LineTo(units, 0)
	var list List
	list.Stroke(&plan, 0, 0, pixelsPerUnit, lineWidth, Color{0, 0, 0, 1})
	picture := list.Commands[0].Picture
	if width, height := picture.Size(); max(width, height) > largestUsefulPicture {
		test.Fatalf("the stroke's picture is %d × %d pixels", width, height)
	}
	if picture.Pixels.Pix[picture.Pixels.PixOffset(picture.Pixels.Rect.Dx()/2, picture.Pixels.Rect.Dy()/2)+3] == 0 {
		test.Error("the middle of the line is not drawn")
	}
}
