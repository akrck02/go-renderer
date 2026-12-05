package overlay

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 65: a large border cut into strips (bd8f313), between its strips.

// A one-pixel border on a circle 6,000 pixels across is a line of even strength all the way round,
// between its strips too: read as TestALargeBorderIsACrispLineOnItsCircle reads it, but at the
// angles where two strips meet (every 12 pixels along the corner, and the 45° point where rows
// give way to columns), which that test's 25° steps pass by. There the line fades to a third, and
// the circle shows as dashes.
func TestALargeThinBorderKeepsItsStrengthWhereItsStripsMeet(test *testing.T) {
	test.Skip("hunter: a 1 px border on a circle of radius 3,000 falls to 0.35–0.45 where strips meet (9.5°, 18.5°, 28°, 45°, … every quadrant), so it looks dashed (severity 2, regression bd8f313)")
	const radius, width = 3000.0, 1.0
	for _, degrees := range []float64{9.5, 18.5, 28, 43.2, 45, 62, 71.5, 80.5} {
		angle := degrees * math.Pi / 180
		middle := radius - width/2
		centreX, centreY := 400-middle*math.Cos(angle), 300-middle*math.Sin(angle)
		painter, err := NewPainter(Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		circle := &draw2d.List{}
		circle.Rectangle(draw2d.Rectangle{X: float32(centreX - radius), Y: float32(centreY - radius), Width: 2 * radius, Height: 2 * radius},
			radius, draw2d.Color{}, draw2d.Color{0, 0, 0, 1}, width)
		quads := painter.Paint(&scene.Overlay{Drawing: circle}, nil, Frame{Width: 800, Height: 600, Scale: 1})
		strongest := 0.0
		for step := -1.0; step <= 1; step += 0.125 {
			distance := middle + step
			if strength, _ := coverageAt(quads, painter.atlas, float32(centreX+distance*math.Cos(angle)), float32(centreY+distance*math.Sin(angle))); strength > strongest {
				strongest = strength
			}
		}
		if strongest < 0.5 {
			test.Errorf("at %v° the line is covered at most %.2f", degrees, strongest)
		}
	}
}
