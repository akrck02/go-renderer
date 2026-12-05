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

// A border zoomed with its circle past largestDiscRadius keeps one picture: a thin one (its width
// fixed, as a map's pin in layout pixels) the ring of its width it is cut from, a thick one (its
// width growing with the radius) and a shadow the one they are stretched from.
func TestABorderAndAShadowZoomedWithTheirCircleShareOnePicture(test *testing.T) {
	atlas := NewAtlas()
	thin, thick := atlas.ring(2*largestDiscRadius, 8), atlas.ring(2*largestDiscRadius, 2*(thickestCutRing+1))
	shadow := atlas.shadow(2*largestDiscRadius-8, 8)
	for factor := 3; factor <= 24; factor++ {
		radius := factor * largestDiscRadius
		if entry := atlas.ring(radius, 8); entry != thin {
			test.Fatalf("a thin ring of radius %d drew a picture of its own", radius)
		}
		if entry := atlas.ring(radius, factor*(thickestCutRing+1)); entry != thick {
			test.Fatalf("a thick ring of radius %d drew a picture of its own", radius)
		}
		if entry := atlas.shadow(radius-4*factor, 4*factor); entry != shadow {
			test.Fatalf("a shadow of radius %d drew a picture of its own", radius)
		}
	}
	if len(atlas.entries) != 3 {
		test.Fatalf("the atlas holds %d pictures; want two rings and the shadow", len(atlas.entries))
	}
}

// A thin border on a circle far rounder than largestDiscRadius is still drawn, faint, not dropped:
// its stretched ring has some coverage.
func TestAThinBorderOnAHugeCircleIsNotDropped(test *testing.T) {
	mask := ringMask(largestDiscRadius, 1.0/sixteenths)
	covered := false
	for _, alpha := range mask.Pix {
		covered = covered || alpha > 0
	}
	if !covered {
		test.Fatal("the thinnest stretched ring covers nothing")
	}
}
