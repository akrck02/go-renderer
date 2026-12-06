package viewpoint

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// The ray through the middle of a window finds what the camera looks at whatever the window's
// shape, perspective or flat, from a pixel square to a strip 100,000 pixels by 1: a phone turned
// on its side, a window being dragged thin. Its tolerance is float32's, after inverting a matrix.
func TestTheMiddleRayFindsTheTargetInWindowsOfAnyShape(test *testing.T) {
	const tolerance = 1e-3
	lens := Lens{Position: graphics.Vector{0, 50, 100, 1}, Target: graphics.Vector{0, 0, 0, 1}}
	for _, size := range [][2]int{{1, 1}, {2, 1}, {1, 2}, {100000, 1}, {1, 100000}, {16384, 16}, {3, 16384}} {
		for _, flatHeight := range []float32{0, 10} {
			lens.OrthographicHeight = flatHeight
			ray, found := RayThrough(lens, size[0], size[1], float64(size[0])/2, float64(size[1])/2)
			point, onGround := ray.PointAtHeight(0)
			if !found || !onGround || math.Hypot(float64(point[0]), float64(point[2])) > tolerance {
				test.Errorf("%d×%d (flat %v): the middle ray met the ground at %v (%v, %v), want the target", size[0], size[1], flatHeight, point, found, onGround)
			}
		}
	}
}
