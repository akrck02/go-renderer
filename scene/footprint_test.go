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
	near := float32(3e38) // with farthest, past float32's range when added
	nearAndFarthest := float32((float64(near) + float64(farthest)) / 2)
	cases := []struct {
		name             string
		minimum, maximum graphics.Vector
		middle           graphics.Vector
		side             float32
	}{
		{"a field", graphics.Vector{-10, -5, 0, 1}, graphics.Vector{30, 50, 20, 1}, graphics.Vector{10, 0, 10, 1}, 40},
		{"nothing", newBoundingBox().minimum, newBoundingBox().maximum, graphics.Vector{0, 0, 0, 1}, 0},
		{"a single point", graphics.Vector{1, 2, 3, 1}, graphics.Vector{1, 2, 3, 1}, graphics.Vector{1, 0, 3, 1}, 0},
		{"near float32's largest", graphics.Vector{near, 0, near, 1}, graphics.Vector{farthest, 0, farthest, 1},
			graphics.Vector{nearAndFarthest, 0, nearAndFarthest, 1}, farthest - near},
		{"past float32's range", graphics.Vector{-farthest, 0, 0, 1}, graphics.Vector{farthest, 0, 0, 1}, graphics.Vector{0, 0, 0, 1}, 0},
	}
	for _, each := range cases {
		middle, side := Footprint(each.minimum, each.maximum)
		if middle != each.middle || side != each.side {
			test.Errorf("%s: footprint %v, side %v, want %v, side %v", each.name, middle, side, each.middle, each.side)
		}
	}
}
