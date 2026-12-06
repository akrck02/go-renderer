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
// give way to columns), which that test's 25° steps pass by. There the line faded to a third, and
// the circle showed as dashes. (Producer a, round 32: the strength is now read as the screen shows
// it, a pixel coloured from its centre with smooth sampling; read at any point along the normal,
// as first written, a one-pixel border on an ordinary 200-pixel circle fails as well.)
func TestALargeThinBorderKeepsItsStrengthWhereItsStripsMeet(test *testing.T) {
	const radius, width = 3000.0, 1.0
	for _, degrees := range []float64{9.5, 18.5, 28, 43.2, 45, 62, 71.5, 80.5} {
		// the circle a quarter of a pixel further each time, so the strips' cuts fall at every
		// place between the screen's pixels
		for _, shift := range []float64{0, 0.25, 0.5, 0.75} {
			angle := degrees * math.Pi / 180
			middle := radius - width/2
			centreX, centreY := 400+shift-middle*math.Cos(angle), 300+shift/2-middle*math.Sin(angle)
			painter, err := NewPainter(Fonts{})
			if err != nil {
				test.Fatal(err)
			}
			circle := &draw2d.List{}
			circle.Rectangle(draw2d.Rectangle{X: float32(centreX - radius), Y: float32(centreY - radius), Width: 2 * radius, Height: 2 * radius},
				radius, draw2d.Color{}, draw2d.Color{0, 0, 0, 1}, width)
			quads := painter.Paint(&scene.Overlay{Drawing: circle}, nil, Frame{Width: 800, Height: 600, Scale: 1})
			// read as the screen shows it (strongestNear); read along the line's normal alone, at
			// any point, a one-pixel line on a circle of 200 pixels falls under half at 64 angles in 180
			strongest := strongestNear(quads, painter.atlas, centreX+middle*math.Cos(angle), centreY+middle*math.Sin(angle))
			if strongest < 0.5 {
				test.Errorf("at %v°, moved %v of a pixel, the line is covered at most %.2f", degrees, shift, strongest)
			}
		}
	}
}
