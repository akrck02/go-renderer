package viewpoint_test

import (
	"fmt"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/viewpoint"
)

// RayThrough finds what the pointer is over: the ray from the camera through a point of the
// window. Here a camera looks straight down from 10 units up, north at the top of an 800 × 600
// window; the ray through the window's middle meets the floor (height 0) right below it, and the
// one through the top edge's middle meets it further north (towards -z), as far as the field of
// view reaches.
func ExampleRayThrough() {
	lens := viewpoint.Lens{Position: graphics.Vector{0, 10, 0, 1}, Target: graphics.Vector{0, 0, 0, 1},
		Up: graphics.Vector{0, 0, -1, 0}}
	for _, point := range [][2]float64{{400, 300}, {400, 0}} {
		ray, found := viewpoint.RayThrough(lens, 800, 600, point[0], point[1])
		if !found {
			continue
		}
		floor, _ := ray.PointAtHeight(0)
		fmt.Printf("pointer at %v meets the floor at x %.1f, z %.1f\n", point, floor[0]+0, floor[2]+0)
	}
	// Output:
	// pointer at [400 300] meets the floor at x 0.0, z 0.0
	// pointer at [400 0] meets the floor at x 0.0, z -4.1
}
