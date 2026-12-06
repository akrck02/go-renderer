package camera

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/viewpoint"
)

// Hunter q, round 116: c51 wraps the orbit's and the walk's yaw into -π…π at every update. A
// person who keeps turning carries the yaw across π, where the wrap takes it to -π.

// largestStep holds a turning key for a second and gives the largest change of the camera's
// look direction (from its position to its target, made of length 1) between two frames.
func largestStep(view controller, key input.Key) float64 {
	state := input.NewState()
	state.WindowWidth, state.WindowHeight = 800, 600
	state.Feed().SetKey(key, true)
	var lens viewpoint.Lens
	view.Update(state, 1.0/60, &lens)
	largest, previous := 0.0, lookOf(lens)
	for range 120 {
		view.Update(state, 1.0/60, &lens)
		state.Feed().EndFrame()
		look := lookOf(lens)
		largest, previous = math.Max(largest, math.Hypot(float64(look[0]-previous[0]), float64(look[2]-previous[2]))), look
	}
	return largest
}

func lookOf(lens viewpoint.Lens) graphics.Vector {
	return graphics.Vector{lens.Target[0] - lens.Position[0], 0, lens.Target[2] - lens.Position[2], 0}.Normalize()
}

// Turning across π, where the yaw wraps to -π, the view turns on smoothly: no frame jumps.
func TestTurningAcrossTheWrapOfTheYawDoesNotJump(test *testing.T) {
	const mostPerFrame = 0.2 // a look direction of length 1: about 11 degrees a frame
	for _, key := range []input.Key{input.KeyLeft, input.KeyRight} {
		orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
		orbit.Yaw = math.Pi - 0.3
		walk := NewWalk(0, 0, 2, 5)
		walk.Yaw = math.Pi - 0.3
		for name, view := range map[string]controller{"orbit": orbit, "walk": walk} {
			if step := largestStep(view, key); step > mostPerFrame {
				test.Errorf("the %s turning with key %v jumped %.2f in a frame", name, key, step)
			}
		}
	}
}
