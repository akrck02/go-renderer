package viewpoint

import (
	"math"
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

// A camera looking straight down with no Up has its far side, -z, at the top of the screen, as a
// map seen from above.
func TestACameraLookingStraightDownTakesMinusZAsUp(test *testing.T) {
	down := Lens{Position: graphics.Vector{3, 10, 4, 1}, Target: graphics.Vector{3, 0, 4, 1}}
	if up := down.UpDirection(); up != (graphics.Vector{0, 0, -1, 0}) {
		test.Errorf("looking straight down, up is %v; want -z", up)
	}
}

// turnsSomething tells whether a view matrix keeps the three directions apart: the determinant of
// its turning part is not zero. One that is zero flattens the whole world onto a line.
func turnsSomething(view graphics.Matrix) bool {
	determinant := view[0]*(view[5]*view[10]-view[9]*view[6]) -
		view[4]*(view[1]*view[10]-view[9]*view[2]) +
		view[8]*(view[1]*view[6]-view[5]*view[2])
	return determinant != 0
}

// A lens with no Up sees the world whichever way it looks: straight down, where the +y it would
// otherwise take lies along its line of sight and LookAt would make a view of nothing, or along
// the ground.
func TestALensWithNoUpSeesTheWorldWhereverItLooks(test *testing.T) {
	for name, position := range map[string]graphics.Vector{
		"straight down":    {0, 10, 0, 1},
		"along the ground": {0, 2, 10, 1},
	} {
		lens := Lens{Position: position, Target: graphics.Vector{0, 0, 0, 1}}
		if !turnsSomething(lens.ViewMatrix()) {
			test.Errorf("looking %s, the view flattens the world: %v", name, lens.ViewMatrix())
		}
	}
}

// A frame of no size (a minimized window) is taken as square, so its projection stays made of
// numbers; any other frame keeps its own width over height, a finite positive number however
// lopsided.
func TestAFramesAspectIsItsWidthOverItsHeightOrOneWithNoSize(test *testing.T) {
	const huge = 1 << 30
	for _, size := range [][2]int{{0, 0}, {400, 0}, {0, 300}, {-1, 5}, {0, huge}, {huge, 0}} {
		if aspect := Aspect(size[0], size[1]); aspect != 1 {
			test.Errorf("a %d × %d frame has aspect %v, want 1", size[0], size[1], aspect)
		}
	}
	for _, size := range [][2]int{{400, 200}, {huge, 1}, {1, huge}} {
		if aspect, want := Aspect(size[0], size[1]), float64(size[0])/float64(size[1]); aspect != want {
			test.Errorf("a %d × %d frame has aspect %v, want %v", size[0], size[1], aspect, want)
		}
	}
}

// A lens's focus is how far ahead it looks at what it shows. One that looks at a point, with no
// Focus or a Focus below 0, focuses on that point; one aimed with Facing focuses a unit ahead,
// however far out its Target lies; and a Focus set after Facing is the one it keeps.
func TestALensFocusesOnItsTargetUnlessItIsGivenAFocus(test *testing.T) {
	atAPoint := Lens{Position: graphics.Vector{0, 3, 4, 1}, Target: graphics.Vector{0, 0, 0, 1}}
	negative := atAPoint
	negative.Focus = -5
	facing := Lens{Position: graphics.Vector{40000, 2, 30000, 1}}.Facing(graphics.Vector{0, 0, -1, 0})
	given := facing
	given.Focus = 12
	for name, check := range map[string]struct {
		lens Lens
		want float32
	}{"at a point": {atAPoint, 5}, "a Focus below 0": {negative, 5}, "facing": {facing, 1}, "given a focus": {given, 12}} {
		if focus := check.lens.FocusDistance(); math.Abs(float64(focus-check.want)) > 1e-5 {
			test.Errorf("%s: focuses %v ahead, want %v", name, focus, check.want)
		}
	}
}

// A camera steps by a frame's time; one that is not a number, infinite or negative is taken for
// a frame that took no time, and every usable one is kept as it is.
func TestAFrameTimeACameraCannotStepByIsTakenForNoTime(test *testing.T) {
	for seconds, want := range map[float64]float64{
		math.NaN(): 0, math.Inf(1): 0, math.Inf(-1): 0, -1: 0, 0: 0, 1.0 / 60: 1.0 / 60, 2: 2,
	} {
		if got := UsableSeconds(seconds); got != want {
			test.Errorf("UsableSeconds(%v) = %v, want %v", seconds, got, want)
		}
	}
}

// A frame of no size gives an aspect of 0 when worked out by hand; the projection takes it as 1,
// as Aspect does, so a perspective or orthographic projection stays made of numbers.
func TestAProjectionForAnAspectOfNothingIsTheSquareOne(test *testing.T) {
	for _, lens := range []Lens{{FieldOfViewRadians: 1, Near: 0.1, Far: 100}, {OrthographicHeight: 10, Near: 0.1, Far: 100}} {
		if lens.ProjectionMatrix(0) != lens.ProjectionMatrix(1) {
			test.Errorf("%+v: an aspect of 0 does not give the square projection", lens)
		}
	}
}
