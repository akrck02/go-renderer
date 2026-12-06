package nintendo3ds

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/viewpoint"
)

// The stereo tests' screen, eye separation and focal distance, in pixels and scene units.
const (
	stereoWidth, stereoHeight = 400, 240
	separation                = 0.2
	focalDistance             = 5
	samePlace                 = 1e-5 // how far apart, in clip units, two eyes see the same place
)

// screenX is where a point falls across the picture, in normalised device units.
func screenX(viewProjection graphics.Matrix, point graphics.Vector) float32 {
	clip := viewProjection.Apply(point)
	return clip[0] / clip[3]
}

// disparity is how far right the left eye sees a point compared with the right eye: positive in
// front of the screen's plane, negative behind it.
func disparity(lens viewpoint.Lens, point graphics.Vector, focal float32) float32 {
	left := screenX(EyeViewProjection(lens, LeftEye, separation, focal, stereoWidth, stereoHeight), point)
	right := screenX(EyeViewProjection(lens, RightEye, separation, focal, stereoWidth, stereoHeight), point)
	return left - right
}

func lookingAhead() viewpoint.Lens {
	return viewpoint.Lens{Position: graphics.Vector{0, 0, 0, 1}, Target: graphics.Vector{0, 0, -1, 1},
		Up: graphics.Vector{0, 1, 0, 0}, FieldOfViewRadians: 1, Near: 0.1, Far: 100}
}

// What lies at the focal distance is on the screen's plane; nearer comes out of it, farther goes in.
func TestTheFocalDistanceIsOnTheScreenNearerComesOut(test *testing.T) {
	lens := lookingAhead()
	if onScreen := disparity(lens, graphics.Vector{0, 0, -focalDistance, 1}, focalDistance); math.Abs(float64(onScreen)) > samePlace {
		test.Errorf("a point at the focal distance has a disparity of %v", onScreen)
	}
	if nearer := disparity(lens, graphics.Vector{0, 0, -2, 1}, focalDistance); nearer <= 0 {
		test.Errorf("a nearer point has a disparity of %v; want it in front of the screen", nearer)
	}
	if farther := disparity(lens, graphics.Vector{0, 0, -10, 1}, focalDistance); farther >= 0 {
		test.Errorf("a farther point has a disparity of %v; want it behind the screen", farther)
	}
}

// With no separation, both eyes see what the camera between them sees.
func TestEyesWithNoSeparationSeeAsTheCamera(test *testing.T) {
	lens := lookingAhead()
	centre := sceneplan.ComputeCameraMatrices(lens, stereoWidth, stereoHeight).ViewProjection
	for _, eye := range []Eye{LeftEye, RightEye} {
		if got := EyeViewProjection(lens, eye, 0, focalDistance, stereoWidth, stereoHeight); got != centre {
			test.Errorf("eye %d without separation: %v; want the camera's %v", eye, got, centre)
		}
	}
}

// A map seen from straight above (orthographic) has no depth: the plane at the focal distance, its
// target, must still lie on the screen, not float in front of it by the whole separation.
func TestAnOrthographicViewKeepsItsFocalPlaneOnTheScreen(test *testing.T) {
	const height = 50
	lens := viewpoint.Lens{Position: graphics.Vector{0, height, 0, 1}, Target: graphics.Vector{0, 0, 0, 1},
		Up: graphics.Vector{0, 0, -1, 0}, OrthographicHeight: 20, Near: 0.1, Far: 100}
	if onScreen := disparity(lens, graphics.Vector{0, 0, 0, 1}, height); math.Abs(float64(onScreen)) > samePlace {
		test.Fatalf("the target of a map at the focal distance has a disparity of %v; want it on the screen", onScreen)
	}
}
