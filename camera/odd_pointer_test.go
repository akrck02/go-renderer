package camera

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
)

// Hunter q, round 110: a pointer or a wheel that reads NaN or infinity for one frame, through the
// three controllers. The stick is already guarded (finiteStick); the pointer and the wheel reach
// Yaw, Pitch, Distance, Span and Target as they come, and clamping keeps a NaN (math.Min and
// math.Max return it), so the view is lost for good after one bad reading.

// controller is what Orbit, Map and Walk share.
type controller interface {
	Update(state *input.State, seconds float64, camera *Lens)
}

// cameraAfterOneOddFrame runs a controller through a frame at rest, one frame of odd input and a
// few at rest again, and gives where the camera ends.
func cameraAfterOneOddFrame(view controller, odd func(feed input.Feed)) Lens {
	state := input.NewState()
	state.WindowWidth, state.WindowHeight = 800, 600
	state.Feed().MoveCursor(10, 10)
	var lens Lens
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
	test.Skip("hunter: a NaN or infinite pointer movement (dragging) or a NaN scroll goes into Yaw, Pitch, Distance, Span or Target unchecked, and the orbit, map and walk cameras are at NaN from then on, as the stick was before finiteStick (severity 1, pre-existing)")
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
