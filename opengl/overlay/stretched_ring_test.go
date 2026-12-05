package overlay

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 62: rings stretched past largestDiscRadius (1b7c882).

// A zoom through a round marker whose border keeps its width (a 24-pixel outline, as a map's pin
// drawn in layout pixels has) keeps few pictures in the atlas: the stretched ring is keyed by its
// width shrunk by the radius, in sixteenths of a pixel, so each step of the zoom finds a new key,
// and the atlas grows to 8192 × 8192 pixels for one marker.
func TestAZoomThroughABorderOfOneWidthKeepsFewPictures(test *testing.T) {
	test.Skip("hunter: a 24-pixel border zoomed from 600 to 24,000 pixels across keeps 119 rings and grows the atlas to 8192 × 8192, 114 MB painted (severity 2, pre-existing, left by 1b7c882)")
	const mostPictures = 16
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	for side := float32(600); side < 24000; side += 40 {
		marker := &draw2d.List{}
		marker.Rectangle(draw2d.Rectangle{X: 400 - side/2, Y: 300 - side/2, Width: side, Height: side}, side/2,
			draw2d.Color{}, draw2d.Color{0, 0, 0, 1}, 24)
		painter.Paint(&scene.Overlay{Drawing: marker}, nil, Frame{Width: 800, Height: 600, Scale: 1})
	}
	if pictures := len(painter.atlas.entries); pictures > mostPictures {
		test.Errorf("one border zoomed keeps %d pictures in an atlas of %v", pictures, painter.atlas.Image.Rect)
	}
}

// A one-pixel border on a large circle is drawn as strongly as it is on a small one: its darkest
// pixel shows at least half its colour. Stretched, the ring is drawn a sixteenth of a pixel wide at
// a radius of 6,000 and stretched 23 times: a black outline becomes a grey haze, 6% at its darkest.
func TestAThinBorderOnALargeCircleKeepsItsStrength(test *testing.T) {
	test.Skip("hunter: a one-pixel ring at radius 2,048 peaks at 32 of 255, at 6,000 at 16: the outline fades away instead of staying a line (severity 2, regression 1b7c882, disclosed as blurry)")
	const halfStrength = 128
	atlas := NewAtlas()
	for _, radius := range []int{2048, 6000} {
		entry := atlas.ring(radius, 1)
		darkest := uint8(0)
		for y := entry.Bounds.Min.Y; y < entry.Bounds.Max.Y; y++ {
			for x := entry.Bounds.Min.X; x < entry.Bounds.Max.X; x++ {
				darkest = max(darkest, atlas.Image.AlphaAt(x, y).A)
			}
		}
		if darkest < halfStrength {
			test.Errorf("a one-pixel border at radius %d shows at most %d of 255", radius, darkest)
		}
	}
}
