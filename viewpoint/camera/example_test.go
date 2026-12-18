package camera_test

import (
	"fmt"
	"math"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/viewpoint"
	"github.com/akrck02/go-renderer/viewpoint/camera"
)

// rounded keeps two decimals and turns -0 into 0, so the examples print what a reader expects.
func rounded(value float64) float64 {
	return math.Round(value*100)/100 + 0
}

// A heading is the way something faces along the ground, in radians clockwise from north (-z),
// as a compass reads. HeadingDirection turns it into a direction to move along, and
// DirectionHeading turns a direction back into a heading.
func ExampleHeadingDirection() {
	for _, degrees := range []float64{0, 90, 180} {
		x, z := camera.HeadingDirection(degrees * math.Pi / 180)
		fmt.Printf("heading %v° moves along x %v, z %v\n", degrees, rounded(x), rounded(z))
	}
	east := camera.DirectionHeading(5, 0) // the direction need not be of unit length
	fmt.Printf("moving towards +x is heading %v°\n", rounded(east*180/math.Pi))
	// Output:
	// heading 0° moves along x 0, z -1
	// heading 90° moves along x 1, z 0
	// heading 180° moves along x 0, z 1
	// moving towards +x is heading 90°
}

// Every controller says which way it faces (Heading) and can be turned to a heading (Face), so a
// program that switches from flying round to walking hands the direction over, as the viewer's
// Tab does: the walker starts looking where the orbit looked.
func ExampleOrbit_Face() {
	orbit := camera.NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
	orbit.Face(math.Pi / 2) // look east
	walk := camera.NewWalk(0, 0, 1.7, 2)
	walk.Face(orbit.Heading())
	fmt.Printf("the orbit faces %v°, the walker %v°\n",
		rounded(orbit.Heading()*180/math.Pi), rounded(walk.Heading()*180/math.Pi))
	// Output:
	// the orbit faces 90°, the walker 90°
}

// LensHeading reads the heading of any lens, whichever controller placed it: here a camera
// standing west of what it looks at, so it faces east, a quarter turn from north.
func ExampleLensHeading() {
	lens := viewpoint.Lens{Position: graphics.Vector{-20, 10, 0, 1}, Target: graphics.Vector{0, 0, 0, 1}}
	fmt.Printf("%v°\n", rounded(camera.LensHeading(lens)*180/math.Pi))
	// Output:
	// 90°
}
