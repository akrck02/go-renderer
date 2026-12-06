package camera

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/viewpoint"
)

// Hunter q, round 110: a pointer or a wheel that reads NaN or infinity for one frame, through the
// three controllers. The stick is already guarded (finiteStick); the pointer and the wheel reach
// Yaw, Pitch, Distance, Span and Target as they come, and clamping keeps a NaN (math.Min and
// math.Max return it), so the view is lost for good after one bad reading.

// controller is what Orbit, Map and Walk share.
type controller interface {
	Update(state *input.State, seconds float64, camera *viewpoint.Lens)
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

// One frame of a pointer dragged to NaN or infinity, or a wheel turned by NaN, leaves every
// controller's camera somewhere: its position and target stay numbers.
func TestAPointerOrWheelThatReadsNaNForAFrameDoesNotLoseTheCamera(test *testing.T) {
	notANumber := math.NaN()
	odd := map[string]func(input.Feed){
		"a drag to NaN":      func(feed input.Feed) { feed.SetButton(input.MouseLeft, true); feed.MoveCursor(notANumber, 5) },
		"a drag to infinity": func(feed input.Feed) { feed.SetButton(input.MouseLeft, true); feed.MoveCursor(math.Inf(1), 5) },
		"a pan to NaN":       func(feed input.Feed) { feed.SetButton(input.MouseRight, true); feed.MoveCursor(notANumber, 5) },
		"a scroll of NaN":    func(feed input.Feed) { feed.AddScroll(notANumber) },
	}
	controllers := map[string]func() controller{
		"orbit": func() controller { return NewOrbit(graphics.Vector{0, 0, 0, 1}, 100) },
		"map":   func() controller { return NewMap(graphics.Vector{0, 0, 0, 1}, 100) },
		"walk":  func() controller { return NewWalk(0, 0, 2, 5) },
	}
	for oddName, feed := range odd {
		for kind, make := range controllers {
			lens := cameraAfterOneOddFrame(make(), feed)
			if !isFinitePoint(lens.Position) || !isFinitePoint(lens.Target) {
				test.Errorf("after %s the %s camera is at %v looking at %v", oddName, kind, lens.Position, lens.Target)
			}
		}
	}
}

// A drag so long that the target would pass float32's range (a cursor read at 1e300 for a frame)
// leaves the map's and the orbit's target where it was, not at infinity.
func TestADragPastTheRangeOfNumbersKeepsTheTarget(test *testing.T) {
	controllers := map[string]func() controller{
		"orbit": func() controller { return NewOrbit(graphics.Vector{0, 0, 0, 1}, 100) },
		"map":   func() controller { return NewMap(graphics.Vector{0, 0, 0, 1}, 100) },
	}
	for kind, make := range controllers {
		lens := cameraAfterOneOddFrame(make(), func(feed input.Feed) {
			feed.SetButton(input.MouseRight, true)
			feed.MoveCursor(1e300, 5)
		})
		if !isFinitePoint(lens.Position) || !isFinitePoint(lens.Target) {
			test.Errorf("after a drag of 1e300 the %s camera is at %v looking at %v", kind, lens.Position, lens.Target)
		}
	}
}

// Two fingers on a window of no height, or read at NaN, leave the orbit somewhere.
func TestATwoFingerGestureOnAnOddWindowDoesNotLoseTheOrbit(test *testing.T) {
	gestures := map[string]struct {
		gesture       input.Gesture
		width, height int
	}{
		"a window of height 0": {input.Gesture{Spread: 1.5, Turn: 0.2, PanX: 30, PanY: 10, CenterX: 100, CenterY: 50}, 800, 0},
		"fingers at NaN":       {input.Gesture{Spread: math.NaN(), Turn: 0.2, CenterX: math.NaN(), CenterY: 50}, 800, 600},
		"a spread of infinity": {input.Gesture{Spread: math.Inf(1), CenterX: 400, CenterY: 300}, 800, 600},
	}
	for name, each := range gestures {
		orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
		orbit.Gesture(each.gesture, each.width, each.height)
		var lens viewpoint.Lens
		orbit.Update(nil, 1.0/60, &lens)
		if !isFinitePoint(lens.Position) || !isFinitePoint(lens.Target) {
			test.Errorf("after %s the orbit is at %v looking at %v", name, lens.Position, lens.Target)
		}
	}
}
