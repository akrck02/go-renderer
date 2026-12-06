package viewer

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
)

// Hunter q, round 134: View.FrameGround with a rectangle whose corners are finite and far out.

// farCorner is a coordinate near float32's largest: finite, as framesGround asks, but adding two of
// them gives infinity.
const farCorner = 3e38

// framesGround lets a rectangle through once its corners are finite, and applyFraming then adds
// the corners in float32 to find the middle: two corners near float32's largest add up to
// infinity, and the cameras are aimed at it for good, as a target that is not a number was. A
// rectangle with finite corners must leave the cameras somewhere finite.
func TestFramingFarFiniteGroundKeepsTheCamerasFinite(test *testing.T) {
	test.Skip("hunter: FrameGround of finite corners near float32's largest aims the cameras at an infinite middle, for good (severity 1, pre-existing)")
	session := newViewer(sample.Island())
	framed := false
	session.edit = func(_ *scene.Scene, _ *input.State, _ float64, view View) {
		if !framed {
			view.FrameGround(farCorner, farCorner, farCorner, farCorner)
			framed = true
		}
	}
	app := newApplication(session, DefaultOptions(), "test")
	app.Input.WindowWidth, app.Input.WindowHeight = 800, 400
	step(test, session, app)
	step(test, session, app)
	for _, coordinate := range append(session.orbit.Target[:], app.Camera.Position[:]...) {
		if math.IsNaN(float64(coordinate)) || math.IsInf(float64(coordinate), 0) {
			test.Fatalf("after framing a far spot the orbit aims at %v and the camera is at %v",
				session.orbit.Target, app.Camera.Position)
		}
	}
}
