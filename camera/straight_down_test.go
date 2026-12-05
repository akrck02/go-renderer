package camera

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// Hunter q, round 59: Lens.UpDirection, ViewMatrix and Aspect (faebcc5).

// turnsSomething tells whether a view matrix keeps the three directions apart: the determinant of
// its turning part is not zero. One that is zero flattens the whole world onto a line.
func turnsSomething(view graphics.Matrix) bool {
	determinant := view[0]*(view[5]*view[10]-view[9]*view[6]) -
		view[4]*(view[1]*view[10]-view[9]*view[2]) +
		view[8]*(view[1]*view[6]-view[5]*view[2])
	return determinant != 0
}

// A camera looking straight down with no Up set sees the ground: the +y that UpDirection gives in
// place of a zero Up lies along that line of sight, so LookAt makes a view of nothing, and the top-down
// view a map or a plan would use draws an empty frame.
func TestACameraLookingStraightDownWithNoUpSeesTheGround(test *testing.T) {
	test.Skip("hunter: a Lens looking straight down with a zero Up gets +y, parallel to its sight, and a view matrix that flattens everything (severity 2, pre-existing, missed by faebcc5)")
	lens := Lens{Position: graphics.Vector{0, 10, 0, 1}, Target: graphics.Vector{0, 0, 0, 1}}
	if !turnsSomething(lens.ViewMatrix()) {
		test.Errorf("the view straight down flattens the world: %v", lens.ViewMatrix())
	}
}

// A camera looking along the ground with no Up set still sees: the lock-in for the usual case.
func TestACameraLookingAlongTheGroundWithNoUpSees(test *testing.T) {
	lens := Lens{Position: graphics.Vector{0, 2, 10, 1}, Target: graphics.Vector{0, 0, 0, 1}}
	if !turnsSomething(lens.ViewMatrix()) {
		test.Errorf("the view flattens the world: %v", lens.ViewMatrix())
	}
}

// Aspect stays a finite, positive number for any frame, however lopsided.
func TestAspectIsPositiveForAnyFrame(test *testing.T) {
	const huge = 1 << 30
	for _, size := range [][2]int{{0, huge}, {huge, 0}, {huge, 1}, {1, huge}, {-1, 5}} {
		if aspect := Aspect(size[0], size[1]); !(aspect > 0) || aspect > huge {
			test.Errorf("Aspect%v = %v", size, aspect)
		}
	}
}
