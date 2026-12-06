package viewer

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
)

// Hunter q, round 130: View.FrameGround with the bounds of nothing.

// A program that frames what the person selected may frame the bounds of nothing: Scene.Bounds of
// a scene with nothing to measure is +Inf to -Inf, as its documentation says, and the middle of
// that is not a number. The cameras then stay where they were: a target that is not a number
// would leave every later frame without a camera, and no drag could bring it back.
func TestFramingTheBoundsOfNothingLeavesTheCamerasWhereTheyWere(test *testing.T) {
	test.Skip("hunter: applyFraming takes the middle of +Inf and -Inf, NaN, as the orbit's and the map's target, and the camera stays at NaN for good, since pan refuses a target that is not finite (severity 2, pre-existing)")
	session := newViewer(sample.Island())
	framed := false
	session.edit = func(_ *scene.Scene, _ *input.State, _ float64, view View) {
		if !framed {
			minimum, maximum := scene.New().Bounds() // nothing selected
			view.FrameGround(minimum[0], minimum[2], maximum[0], maximum[2])
			framed = true
		}
	}
	app := newApplication(session, DefaultOptions(), "test")
	app.Input.WindowWidth, app.Input.WindowHeight = 800, 400
	before := session.orbit.Target
	step(test, session, app)
	step(test, session, app)
	for _, coordinate := range app.Camera.Position {
		if math.IsNaN(float64(coordinate)) || math.IsInf(float64(coordinate), 0) {
			test.Fatalf("after framing nothing the camera is at %v (the orbit aims at %v, it aimed at %v)",
				app.Camera.Position, session.orbit.Target, before)
		}
	}
}
