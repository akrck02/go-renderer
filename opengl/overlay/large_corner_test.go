package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// A zoom through round corners larger than largestDiscRadius draws one disc for all of them, not
// one for each radius: the atlas does not fill up while a map's pin grows.
func TestCornersRounderThanTheLargestDiscShareOne(test *testing.T) {
	atlas := NewAtlas()
	first := atlas.disc(largestDiscRadius)
	for radius := largestDiscRadius + 1; radius < 4*largestDiscRadius; radius += 37 {
		if entry := atlas.disc(radius); entry != first {
			test.Fatalf("a corner of %d pixels drew a disc of its own", radius)
		}
	}
	if len(atlas.entries) != 1 {
		test.Fatalf("the atlas holds %d pictures; want the one disc", len(atlas.entries))
	}
}

// A corner rounder than the largest disc stretches the disc's quarter over it: the corner's quad
// covers the corner on the screen and the whole quarter in the atlas.
func TestALargeCornerStretchesTheDiscsQuarter(test *testing.T) {
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	const side = 8 * largestDiscRadius
	marker := &draw2d.List{}
	marker.Rectangle(draw2d.Rectangle{Width: side, Height: side}, side/2, draw2d.Color{1, 0, 0, 1}, draw2d.Color{}, 0)
	quads := painter.Paint(&scene.Overlay{Drawing: marker}, nil, Frame{Width: side, Height: side, Scale: 1})
	disc := painter.atlas.disc(largestDiscRadius).Bounds
	corner := quads[0]
	wantScreen := [4]float32{0, 0, side / 2, side / 2}
	wantAtlas := [4]float32{float32(disc.Min.X), float32(disc.Min.Y), float32(disc.Min.X + largestDiscRadius), float32(disc.Min.Y + largestDiscRadius)}
	if corner.Screen != wantScreen || corner.Atlas != wantAtlas {
		test.Errorf("the top left corner is drawn %v from %v; want %v from %v", corner.Screen, corner.Atlas, wantScreen, wantAtlas)
	}
}
