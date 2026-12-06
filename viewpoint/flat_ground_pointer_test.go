package viewpoint

import (
	"math"
	"math/rand"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// A flat floor at the scene's lowest height is the most common ground there is: a plain with
// houses on it, or a scene that is nothing but the plain. A click anywhere on it must find it,
// where the flat plane at that height says, however the camera looks down at it.
func TestAPointerFindsAFlatGroundAtTheScenesLowestHeight(test *testing.T) {
	const cameras = 500
	random := rand.New(rand.NewSource(1))
	for _, tallest := range []float32{0, 10} {
		for trial := 0; trial < cameras; trial++ {
			level := float32(random.Intn(5)) - 2
			scale := []float32{1, 3}[random.Intn(2)]
			ground := func(x, z float32) (float32, bool) { return level, true }
			view := Lens{
				Position: graphics.Vector{random.Float32()*100 - 50, (level + 1 + random.Float32()*50) * scale, random.Float32()*100 - 50, 1},
				Target:   graphics.Vector{random.Float32()*100 - 50, level * scale, random.Float32()*100 - 50, 1},
			}
			ray, _ := RayThrough(view, 100, 100, 50, 50)
			point, hit := ray.PointOnGround(ground, scale, level, level+tallest)
			if !hit {
				test.Fatalf("a scene %v tall over a floor at %v (scale %v): the pointer missed the floor from %v", tallest, level, scale, view.Position)
			}
			plane, _ := ray.PointAtHeight(level * scale)
			if math.Abs(float64(point[0]-plane[0])) > 1e-2 || math.Abs(float64(point[2]-plane[2])) > 1e-2 || math.Abs(float64(point[1]-level)) > 1e-3 {
				test.Fatalf("the pointer found %v, want the floor's point %v at height %v", point, plane, level)
			}
		}
	}
}
