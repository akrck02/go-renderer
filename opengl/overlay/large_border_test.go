package overlay

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// coverageAt is how much of a quad list's colour reaches a point on screen, read from the atlas
// at the nearest texel, blended as the GPU does; and how many quads cover the point.
func coverageAt(quads []Quad, atlas *Atlas, x, y float32) (float64, int) {
	uncovered, covering := 1.0, 0
	for _, quad := range quads {
		screen, inAtlas := quad.Screen, quad.Atlas
		if x < screen[0] || x >= screen[2] || y < screen[1] || y >= screen[3] {
			continue
		}
		covering++
		atlasX := inAtlas[0] + (x-screen[0])/(screen[2]-screen[0])*(inAtlas[2]-inAtlas[0])
		atlasY := inAtlas[1] + (y-screen[1])/(screen[3]-screen[1])*(inAtlas[3]-inAtlas[1])
		alpha := float64(atlas.Image.AlphaAt(int(math.Floor(float64(atlasX))), int(math.Floor(float64(atlasY)))).A) / 255
		uncovered *= 1 - alpha*float64(quad.Color[3])
	}
	return 1 - uncovered, covering
}

// A border on a circle far larger than largestDiscRadius is drawn where the circle is, as a line
// of its own width, at every angle: strong on its middle, drawn once there, and clear a couple of
// pixels to either side.
func TestALargeBorderIsACrispLineOnItsCircle(test *testing.T) {
	const radius = 3000
	for _, width := range []float64{1, 24} {
		for degrees := 5.0; degrees < 360; degrees += 25 {
			angle := degrees * math.Pi / 180
			middle := radius - width/2
			centreX, centreY := 400-middle*math.Cos(angle), 300-middle*math.Sin(angle)
			painter, err := NewPainter(Fonts{})
			if err != nil {
				test.Fatal(err)
			}
			circle := &draw2d.List{}
			circle.Rectangle(draw2d.Rectangle{X: float32(centreX - radius), Y: float32(centreY - radius), Width: 2 * radius, Height: 2 * radius},
				radius, draw2d.Color{}, draw2d.Color{0, 0, 0, 1}, float32(width))
			quads := painter.Paint(&scene.Overlay{Drawing: circle}, nil, Frame{Width: 800, Height: 600, Scale: 1})
			at := func(distance float64) (float64, int) {
				return coverageAt(quads, painter.atlas, float32(centreX+distance*math.Cos(angle)), float32(centreY+distance*math.Sin(angle)))
			}
			// a line one pixel wide between two pixels is half in each, so the strongest point a
			// pixel either side of the middle is the line's strength
			strongest, covering := 0.0, 0
			for step := -1.0; step <= 1; step += 0.25 {
				if strength, quads := at(middle + step); strength > strongest {
					strongest, covering = strength, quads
				}
			}
			if strongest < 0.5 || covering != 1 {
				test.Errorf("width %v at %v°: the line is covered at most %.2f, by %d quads", width, degrees, strongest, covering)
			}
			for _, beside := range []float64{radius + 2, radius - width - 2} {
				if strength, _ := at(beside); strength > 0.1 {
					test.Errorf("width %v at %v°: %.1f from the centre is covered %.2f", width, degrees, beside, strength)
				}
			}
		}
	}
}

// A large border costs only the strips the frame shows: a circle far past the frame draws a few
// hundred quads, not one for every strip around it.
func TestALargeBorderDrawsOnlyWhatTheFrameShows(test *testing.T) {
	painter, err := NewPainter(Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	const side = 24000
	circle := &draw2d.List{}
	circle.Rectangle(draw2d.Rectangle{X: -side + 400, Y: 300 - side/2, Width: side, Height: side}, side/2,
		draw2d.Color{}, draw2d.Color{0, 0, 0, 1}, 2)
	if quads := painter.Paint(&scene.Overlay{Drawing: circle}, nil, Frame{Width: 800, Height: 600, Scale: 1}); len(quads) > 200 {
		test.Errorf("one large border drew %d quads", len(quads))
	}
}
