package scene

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// Cameras and shadows are fitted to a scene's footprint, so it must be a number whatever the
// scene holds: a middle on the ground and a side, or a side of 0 the caller replaces when there is
// nothing to measure.
func TestAFootprintIsTheMiddleAndLongerSideOnTheGround(test *testing.T) {
	farthest := float32(math.MaxFloat32)
	cases := []struct {
		name             string
		minimum, maximum graphics.Vector
		middle           graphics.Vector
		side             float32
	}{
		{"a field", graphics.Vector{-10, -5, 0, 1}, graphics.Vector{30, 50, 20, 1}, graphics.Vector{10, 0, 10, 1}, 40},
		{"nothing", newBoundingBox().minimum, newBoundingBox().maximum, graphics.Vector{0, 0, 0, 1}, 0},
		{"a single point", graphics.Vector{1, 2, 3, 1}, graphics.Vector{1, 2, 3, 1}, graphics.Vector{1, 0, 3, 1}, 0},
		{"past float32's range", graphics.Vector{-farthest, 0, 0, 1}, graphics.Vector{farthest, 0, 0, 1}, graphics.Vector{0, 0, 0, 1}, 0},
	}
	for _, each := range cases {
		middle, side := Footprint(each.minimum, each.maximum)
		if middle != each.middle || side != each.side {
			test.Errorf("%s: footprint %v, side %v, want %v, side %v", each.name, middle, side, each.middle, each.side)
		}
	}
}
