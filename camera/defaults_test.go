package camera

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

func TestALensTakesTheDefaultsOnlyWhereItSaysNothing(test *testing.T) {
	field, near, far := Lens{}.Projection()
	if field != DefaultFieldOfViewRadians || near != DefaultNear || far != DefaultFar {
		test.Errorf("an empty lens gives %v, %v, %v; want the defaults", field, near, far)
	}
	field, near, far = Lens{FieldOfViewRadians: 1, Near: 2, Far: 3}.Projection()
	if field != 1 || near != 2 || far != 3 {
		test.Errorf("a lens of 1, 2, 3 gives %v, %v, %v", field, near, far)
	}
}

// A Lens with no Up looks with +y up, the one default its view matrix and RayThrough share: a
// pick through it finds what is drawn.
func TestALensWithNoUpLooksWithYUp(test *testing.T) {
	lens := Lens{Position: graphics.Vector{0, 5, 10, 1}}
	withUp := lens
	withUp.Up = graphics.Vector{0, 1, 0, 0}
	if lens.ViewMatrix() != withUp.ViewMatrix() {
		test.Errorf("the view of a Lens with no Up is %v; want %v", lens.ViewMatrix(), withUp.ViewMatrix())
	}
	ray, found := RayThrough(lens, 400, 300, 200, 150)
	rayWithUp, _ := RayThrough(withUp, 400, 300, 200, 150)
	if !found || ray != rayWithUp {
		test.Errorf("the ray through a Lens with no Up is %v (%v); want %v", ray, found, rayWithUp)
	}
}

// A frame of no size (a minimized window) is taken as square, so its projection stays made of
// numbers; any other frame keeps its own width over height.
func TestAFrameOfNoSizeHasTheAspectOfASquare(test *testing.T) {
	for _, size := range [][2]int{{0, 0}, {400, 0}, {0, 300}} {
		if aspect := Aspect(size[0], size[1]); aspect != 1 {
			test.Errorf("a %d × %d frame has aspect %v, want 1", size[0], size[1], aspect)
		}
	}
	if aspect := Aspect(400, 200); aspect != 2 {
		test.Errorf("a 400 × 200 frame has aspect %v, want 2", aspect)
	}
}

// A camera looking straight down with no Up has its far side, -z, at the top of the screen, as a
// map seen from above; one looking along the ground keeps +y.
func TestACameraLookingStraightDownTakesMinusZAsUp(test *testing.T) {
	down := Lens{Position: graphics.Vector{3, 10, 4, 1}, Target: graphics.Vector{3, 0, 4, 1}}
	if up := down.UpDirection(); up != (graphics.Vector{0, 0, -1, 0}) {
		test.Errorf("looking straight down, up is %v; want -z", up)
	}
	along := Lens{Position: graphics.Vector{0, 2, 10, 1}}
	if up := along.UpDirection(); up != (graphics.Vector{0, 1, 0, 0}) {
		test.Errorf("looking along the ground, up is %v; want +y", up)
	}
}
