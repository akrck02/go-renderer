package camera

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/viewpoint"
)

// A stick with an axis that is not a number, or is infinite, is at rest for every camera; a
// finite lean, however odd, is kept.
func TestAStickThatIsNotFiniteIsAtRest(test *testing.T) {
	for _, odd := range [][2]float64{{math.NaN(), 0.5}, {0.5, math.Inf(-1)}, {math.Inf(1), math.NaN()}} {
		if x, y := finiteStick(odd[0], odd[1]); x != 0 || y != 0 {
			test.Errorf("a stick reading %v leans %v, %v; want at rest", odd, x, y)
		}
	}
	if x, y := finiteStick(0.5, -1); x != 0.5 || y != -1 {
		test.Errorf("a stick reading 0.5, -1 leans %v, %v", x, y)
	}
}

// isFinitePoint tells whether a point's three coordinates are numbers.
func isFinitePoint(point graphics.Vector) bool {
	for _, value := range point[:3] {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return false
		}
	}
	return true
}

// cameraAfterOneOddFrame runs a controller through a frame at rest, one frame of odd input and a
// few at rest again, and gives where the camera ends.
func cameraAfterOneOddFrame(view controller, odd func(feed input.Feed)) viewpoint.Lens {
	state := input.NewState()
	state.WindowWidth, state.WindowHeight = 800, 600
	state.Feed().MoveCursor(10, 10)
	var lens viewpoint.Lens
	view.Update(state, 1.0/60, &lens)
	state.Feed().EndFrame()
	odd(state.Feed())
	for range 4 {
		view.Update(state, 1.0/60, &lens)
		state.Feed().EndFrame()
		state.Feed().SetButton(input.MouseLeft, false)
		state.Feed().SetButton(input.MouseRight, false)
		state.Feed().MoveCursor(10, 10)
	}
	return lens
}

// oddFrames are input no person makes, as a driver's glitch gives it for one frame: a pointer, a
// wheel or a stick that reads NaN or infinity, a scroll as large as a float holds, a drag so long
// the target would pass float32's range.
var oddFrames = map[string]func(input.Feed){
	"a drag to NaN":          func(feed input.Feed) { feed.SetButton(input.MouseLeft, true); feed.MoveCursor(math.NaN(), 5) },
	"a drag to infinity":     func(feed input.Feed) { feed.SetButton(input.MouseLeft, true); feed.MoveCursor(math.Inf(1), 5) },
	"a pan to NaN":           func(feed input.Feed) { feed.SetButton(input.MouseRight, true); feed.MoveCursor(math.NaN(), 5) },
	"a pan to 1e300":         func(feed input.Feed) { feed.SetButton(input.MouseRight, true); feed.MoveCursor(1e300, 5) },
	"a scroll of NaN":        func(feed input.Feed) { feed.AddScroll(math.NaN()) },
	"the largest scroll in":  func(feed input.Feed) { feed.AddScroll(math.MaxFloat64) },
	"the largest scroll out": func(feed input.Feed) { feed.AddScroll(-math.MaxFloat64) },
	"an infinite scroll in":  func(feed input.Feed) { feed.AddScroll(math.Inf(1)) },
	"an infinite scroll out": func(feed input.Feed) { feed.AddScroll(math.Inf(-1)) },
	"a stick at NaN":         func(feed input.Feed) { feed.SetStick(math.NaN(), 0) },
	"a stick at infinity":    func(feed input.Feed) { feed.SetStick(math.Inf(1), 0) },
}

// One frame of input no person makes leaves every controller's camera somewhere: its position
// and target stay numbers. Clamping alone would not do it: math.Min and math.Max return a NaN
// they are given, and a camera moved by NaN is nowhere from then on.
func TestOneFrameOfInputNoPersonMakesLeavesEveryCameraSomewhere(test *testing.T) {
	controllers := map[string]func() controller{
		"orbit": func() controller { return NewOrbit(graphics.Vector{0, 0, 0, 1}, 100) },
		"map":   func() controller { return NewMap(graphics.Vector{0, 0, 0, 1}, 100) },
		"walk":  func() controller { return NewWalk(0, 0, 2, 5) },
	}
	for oddName, feed := range oddFrames {
		for kind, make := range controllers {
			lens := cameraAfterOneOddFrame(make(), feed)
			if !isFinitePoint(lens.Position) || !isFinitePoint(lens.Target) {
				test.Errorf("after %s the %s camera is at %v looking at %v", oddName, kind, lens.Position, lens.Target)
			}
		}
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

// largestStep holds a turning key for a second and gives the largest turn of the camera's look
// along the ground (LensHeading), in radians, between two frames.
func largestStep(view controller, key input.Key) float64 {
	state := input.NewState()
	state.WindowWidth, state.WindowHeight = 800, 600
	state.Feed().SetKey(key, true)
	var lens viewpoint.Lens
	view.Update(state, 1.0/60, &lens)
	largest, previous := 0.0, LensHeading(lens)
	for range 120 {
		view.Update(state, 1.0/60, &lens)
		state.Feed().EndFrame()
		look := LensHeading(lens)
		largest, previous = math.Max(largest, math.Abs(wrapAngle(look-previous))), look
	}
	return largest
}

// Turning across π, where the yaw wraps to -π, the view turns on smoothly: no frame jumps.
func TestTurningAcrossTheWrapOfTheYawDoesNotJump(test *testing.T) {
	const mostPerFrame = 0.2 // radians: about 11 degrees a frame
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
