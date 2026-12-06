package camera

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/viewpoint"
)

// Hunter q, round 114: c50 keeps the orbit's target where it was when a drag would send it past
// float32's range, and ignores a gesture with a part that is not a number. A gesture whose parts
// are all numbers, but huge (a finger read at 1e300 for a frame), takes neither guard.

// Two fingers whose middle jumps to 1e300 for a frame leave the orbit somewhere, as a drag of
// 1e300 does.
func TestAHugeButFiniteGestureDoesNotLoseTheOrbit(test *testing.T) {
	orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
	orbit.Gesture(input.Gesture{Spread: 1, PanX: 1e300, CenterX: 1e300, CenterY: 300}, 800, 600)
	var lens viewpoint.Lens
	orbit.Update(nil, 1.0/60, &lens)
	if !isFinitePoint(lens.Position) || !isFinitePoint(lens.Target) {
		test.Errorf("after the gesture the orbit is at %v looking at %v", lens.Position, lens.Target)
	}
}

// A turn so large it would leave the yaw near 5e297, where a few hundredths more change nothing,
// is wrapped: the orbit and the walk turn again with the next small drag.
func TestAHugeTurnLeavesTheCameraAbleToTurnAgain(test *testing.T) {
	for kind, make := range map[string]func() controller{
		"orbit": func() controller { return NewOrbit(graphics.Vector{0, 0, 0, 1}, 100) },
		"walk":  func() controller { return NewWalk(0, 0, 2, 5) },
	} {
		view := make()
		cameraAfterOneOddFrame(view, func(feed input.Feed) {
			feed.SetButton(input.MouseLeft, true)
			feed.MoveCursor(1e300, 5)
		})
		before := yawOf(view)
		state := input.NewState()
		state.WindowWidth, state.WindowHeight = 800, 600
		state.Feed().MoveCursor(100, 100)
		var lens viewpoint.Lens
		view.Update(state, 1.0/60, &lens)
		state.Feed().EndFrame()
		state.Feed().SetButton(input.MouseLeft, true)
		state.Feed().MoveCursor(110, 100)
		view.Update(state, 1.0/60, &lens)
		if after := yawOf(view); after == before || math.Abs(before) > math.Pi {
			test.Errorf("the %s's yaw went from %v to %v with a small drag after a huge one", kind, before, after)
		}
	}
}

// yawOf is an orbit's or a walk's yaw.
func yawOf(view controller) float64 {
	if orbit, isOrbit := view.(*Orbit); isOrbit {
		return orbit.Yaw
	}
	return view.(*Walk).Yaw
}
