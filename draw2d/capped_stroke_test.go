package draw2d

import "testing"

// Around the cap, rounding must never push a stroke's picture one pixel past what the overlay keeps.
func TestAStrokeNearTheCapNeverPassesTheLargestPicture(test *testing.T) {
	for length := float32(1015); length < 1030; length += 1.37 {
		for _, width := range []float32{0.3, 1, 7.3} {
			path := &Path{}
			path.MoveTo(0, 0)
			path.LineTo(length, length/3)
			picture := path.strokePicture(path.Bounds(), strokeSize{scale: 1, width: width})
			if side := max(picture.Pixels.Rect.Dx(), picture.Pixels.Rect.Dy()); side > maximumStrokePictureSide {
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
