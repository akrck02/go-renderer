package nintendo3ds

import (
	"testing"

	"github.com/akrck02/go-renderer/camera"
	"github.com/akrck02/go-renderer/graphics"
)

// Hunter q, round 71: the 3D slider's eyes for cameras that leave Up to its default.

// A lens with no Up looks with +y up (camera.UpDirection), and is how the cameras' controllers
// and the examples make one. Its eyes must still stand apart: a point nearer than the focal
// distance comes out of the screen. The eyes take their right from the raw Up, which is zero, so
// both see the same picture and the slider gives no depth.
func TestEyesOfALensWithNoUpStandApart(test *testing.T) {
	test.Skip("hunter: a lens with Up left zero gets no depth from the 3D slider: the eyes' right is worked out from the raw Up (severity 2, pre-existing)")
	lens := lookingAhead()
	lens.Up = graphics.Vector{}
	if nearer := disparity(lens, graphics.Vector{0, 0, -2, 1}, focalDistance); nearer <= 0 {
		test.Errorf("a nearer point has a disparity of %v; want it in front of the screen", nearer)
	}
}

// A map seen straight down with no Up takes -z as up (UpDirection); its eyes must stand apart
// along x then, and the target stay on the screen's plane.
func TestEyesOfAMapSeenStraightDownWithNoUpStandApart(test *testing.T) {
	test.Skip("hunter: a straight-down lens with Up left zero gets no depth from the 3D slider (severity 2, pre-existing)")
	const height = 50
	lens := camera.Lens{Position: graphics.Vector{0, height, 0, 1}, Target: graphics.Vector{0, 0, 0, 1}, FieldOfViewRadians: 1, Near: 0.1, Far: 100}
	if nearer := disparity(lens, graphics.Vector{0, 40, 0, 1}, height); nearer <= 0 {
		test.Errorf("a point above the ground has a disparity of %v; want it in front of the screen", nearer)
	}
}

// With the slider all the way down a program passes no separation: one picture, as the camera's.
// All the way up, the eyes' pictures differ but keep numbers (no NaN from a tiny or huge focal
// distance at the slider's full separation).
func TestTheSliderAtFullKeepsTheEyesFinite(test *testing.T) {
	lens := lookingAhead()
	for _, focal := range []float32{0.1, 5, 1e6} {
		for _, eye := range []Eye{LeftEye, RightEye} {
			matrix := EyeViewProjection(lens, eye, 1, focal, stereoWidth, stereoHeight)
			for _, value := range matrix {
				if value != value {
					test.Fatalf("eye %d at focal %v has NaN: %v", eye, focal, matrix)
				}
			}
		}
	}
}
