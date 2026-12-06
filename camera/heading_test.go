package camera

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/viewpoint"
)

// facedAlongGround is the way a lens looks along the ground, of unit length.
func facedAlongGround(lens viewpoint.Lens) (x, z float64) {
	x, z = float64(lens.Target[0]-lens.Position[0]), float64(lens.Target[2]-lens.Position[2])
	length := math.Hypot(x, z)
	return x / length, z / length
}

// Code that hands the way one controller faces to another (the viewer's Tab, from the orbit to
// walking and back) relies on Heading and Face meaning the same for both: what the lens shows.
func TestEveryControllerFacesTheHeadingItIsGiven(test *testing.T) {
	controllers := map[string]interface {
		Face(heading float64)
		Heading() float64
		Update(state *input.State, seconds float64, camera *viewpoint.Lens)
	}{
		"orbit": NewOrbit(graphics.Vector{0, 0, 0, 1}, 10),
		"walk":  NewWalk(0, 0, 1.7, 1),
	}
	for name, controller := range controllers {
		for _, heading := range []float64{0, 0.5, 2, -2.5} {
			controller.Face(heading)
			var lens viewpoint.Lens
			controller.Update(input.NewState(), 0, &lens)
			wantX, wantZ := HeadingDirection(heading)
			if x, z := facedAlongGround(lens); math.Abs(x-wantX) > 1e-4 || math.Abs(z-wantZ) > 1e-4 {
				test.Errorf("%s facing %v looks along (%.3f, %.3f); want (%.3f, %.3f)", name, heading, x, z, wantX, wantZ)
			}
			if got := controller.Heading(); math.Abs(got-heading) > 1e-9 {
				test.Errorf("%s faced %v says it faces %v", name, heading, got)
			}
		}
	}
}

// North is −z and east +x, the rule the sun's azimuth and the map's turns are given in too.
func TestAHeadingIsMeasuredClockwiseFromNorth(test *testing.T) {
	for _, way := range []struct {
		heading, x, z float64
	}{{0, 0, -1}, {math.Pi / 2, 1, 0}, {math.Pi, 0, 1}, {-math.Pi / 2, -1, 0}} {
		x, z := HeadingDirection(way.heading)
		if math.Abs(x-way.x) > 1e-9 || math.Abs(z-way.z) > 1e-9 {
			test.Errorf("heading %v faces (%v, %v); want (%v, %v)", way.heading, x, z, way.x, way.z)
		}
		if back := DirectionHeading(x, z); math.Abs(math.Remainder(back-way.heading, 2*math.Pi)) > 1e-9 {
			test.Errorf("the direction of heading %v reads back as %v", way.heading, back)
		}
	}
}
