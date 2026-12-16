package sceneplan

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// A point with any of x, y or z not finite (a node scaled by zero, a mesh's broken vertex) is left
// out of a scene's size: it would stretch the box to infinity, or turn its corners into NaN, and
// with them the ground depth map fitted around it.
func TestAPointNotFiniteOnAnyAxisLeavesTheBoxAsItWas(test *testing.T) {
	notANumber, infinity := float32(math.NaN()), float32(math.Inf(1))
	for axis := range 3 {
		for _, value := range []float32{notANumber, infinity, -infinity} {
			bounds := emptyBox()
			bounds.include(graphics.Vector{0, 0, 0, 1})
			bounds.include(graphics.Vector{1, 1, 1, 1})
			before := bounds
			point := graphics.Vector{0.5, 0.5, 0.5, 1}
			point[axis] = value
			bounds.includeFinite(point)
			if bounds != before {
				test.Errorf("a point with %v on axis %d changed the box to %v", value, axis, bounds)
			}
		}
	}
}
