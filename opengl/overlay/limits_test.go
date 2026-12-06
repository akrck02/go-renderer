package overlay

import (
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// smallDeviceSide is the largest texture of a made-up small GPU, small enough to fill in a test.
const smallDeviceSide = 256

// paintOnASmallDevice paints a list for a few frames with a painter kept within smallDeviceSide,
// and returns the painter and every warning it gave.
func paintOnASmallDevice(test *testing.T, list *draw2d.List, frames int) (*Painter, []string) {
	test.Helper()
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	var warnings []string
	painter.Warn = func(message string) { warnings = append(warnings, message) }
	painter.SetLargestTextureSide(smallDeviceSide)
	for range frames {
		painter.Paint(&scene.Overlay{Drawing: list}, nil, Frame{Width: 800, Height: 600})
	}
	return painter, warnings
}

// writeMoreThanTheSmallAtlasHolds writes sixty-two letters and digits at 96 pixels: far more
// glyphs than a 256-pixel atlas holds.
func writeMoreThanTheSmallAtlasHolds(list *draw2d.List) {
	list.Text("ABCDEFGHIJKLMNOPQRSTUVWXYZ", 0, 100, 96, draw2d.Bold, white)
	list.Text("abcdefghijklmnopqrstuvwxyz", 0, 200, 96, draw2d.Bold, white)
	list.Text("0123456789", 0, 300, 96, draw2d.Bold, white)
}

func TestTheAtlasNeverGrowsPastTheDevicesLargestTexture(test *testing.T) {
	var list draw2d.List
	writeMoreThanTheSmallAtlasHolds(&list)
	painter, _ := paintOnASmallDevice(test, &list, 1)
	if side := painter.Atlas().Size(); side > smallDeviceSide {
		test.Errorf("the atlas is %d pixels a side on a device that takes %d", side, smallDeviceSide)
	}
}

// q's case: five pictures as large as the device's textures never ask for a larger image; one
// of them, with its border, still fits alone.
func TestThePicturesImageNeverGrowsPastTheDevicesLargestTexture(test *testing.T) {
	var list draw2d.List
	for number := range 5 {
		area := draw2d.Rectangle{X: float32(number * 100), Width: 100, Height: 100}
		list.Image(stripes(smallDeviceSide, smallDeviceSide), area, 0, white)
	}
	painter, _ := paintOnASmallDevice(test, &list, 1)
	if side := painter.Pictures().Size(); side == 0 || side > smallDeviceSide {
		test.Errorf("the pictures image is %d pixels a side on a device that takes %d", side, smallDeviceSide)
	}
	if len(painter.Pictures().entries) == 0 {
		test.Error("no picture fits, though one, shrunk to leave room for its border, would")
	}
}

func TestAFullAtlasIsReportedOnceWithItsCode(test *testing.T) {
	var list draw2d.List
	writeMoreThanTheSmallAtlasHolds(&list)
	_, warnings := paintOnASmallDevice(test, &list, 3)
	if len(warnings) != 1 || !strings.HasPrefix(warnings[0], atlasFull.Name()) {
		test.Fatalf("three frames past a full atlas warned %q; want one warning starting %s", warnings, atlasFull.Name())
	}
}

func TestAFullPicturesImageIsReportedOnceWithItsCode(test *testing.T) {
	var list draw2d.List
	for number := range 2 {
		list.Image(stripes(smallDeviceSide, smallDeviceSide), draw2d.Rectangle{X: float32(number * 100), Width: 100, Height: 100}, 0, white)
	}
	_, warnings := paintOnASmallDevice(test, &list, 3)
	if len(warnings) != 1 || !strings.HasPrefix(warnings[0], atlasFull.Name()) {
		test.Fatalf("two pictures that cannot share the image warned %q; want one %s", warnings, atlasFull.Name())
	}
}

func TestAnOverlayThatFitsWarnsNothing(test *testing.T) {
	var list draw2d.List
	list.Text("Harbour", 0, 20, 14, draw2d.Regular, white)
	list.Image(stripes(64, 64), draw2d.Rectangle{Width: 64, Height: 64}, 0, white)
	if _, warnings := paintOnASmallDevice(test, &list, 2); len(warnings) != 0 {
		test.Fatalf("a small overlay warned %q", warnings)
	}
}

// A negative side would make a rectangle that reads as a positive one turned around; it holds
// nothing, as 0 does, and the frame goes on with one warning.
func TestANegativeSideHoldsNothing(test *testing.T) {
	var list draw2d.List
	list.Text("Harbour", 0, 40, 20, draw2d.Regular, white)
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	var warnings []string
	painter.Warn = func(message string) { warnings = append(warnings, message) }
	painter.SetLargestTextureSide(-64)
	painter.Paint(&scene.Overlay{Drawing: &list}, nil, Frame{Width: 800, Height: 600})
	if side := painter.Atlas().Size(); side != 0 || len(warnings) != 1 {
		test.Errorf("a side of -64 gave an atlas of %d and warned %q", side, warnings)
	}
}
