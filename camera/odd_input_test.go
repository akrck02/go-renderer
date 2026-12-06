package camera

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/viewpoint"
)

// Hunter q, round 91: input values no person makes, through the orbit camera.

// isFinitePoint tells whether a point's three coordinates are numbers.
func isFinitePoint(point graphics.Vector) bool {
	for _, value := range point[:3] {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return false
		}
	}
	return true
}

// orbitAfter runs an orbit camera through one frame of odd input and then a few of none, and
// gives where the camera ends.
func orbitAfter(odd func(feed input.Feed)) viewpoint.Lens {
	orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
	state := input.NewState()
	state.WindowWidth, state.WindowHeight = 800, 600
	var lens viewpoint.Lens
	odd(state.Feed())
	for range 4 {
		orbit.Update(state, 1.0/60, &lens)
		state.Feed().EndFrame()
		state.Feed().SetStick(0, 0)
	}
	return lens
}

// A scroll as large as a float holds, either way, or infinite, zooms to the nearest or farthest
// the orbit allows: the camera stays somewhere.
func TestAnEnormousScrollZoomsToTheOrbitsLimit(test *testing.T) {
	for _, scroll := range []float64{math.MaxFloat64, -math.MaxFloat64, math.Inf(1), math.Inf(-1)} {
		if lens := orbitAfter(func(feed input.Feed) { feed.AddScroll(scroll) }); !isFinitePoint(lens.Position) {
			test.Errorf("after a scroll of %v the camera is at %v", scroll, lens.Position)
		}
	}
}

// A pad's stick that reads NaN or infinity for one frame (a driver's glitch) does not lose the
// camera: input takes it as the stick held, and the orbit moves its target by NaN, which clamping
// keeps (math.Min and math.Max return NaN), so the camera is nowhere from then on and the scene is
// gone for good.
func TestAStickThatReadsNaNOrInfinityForAFrameDoesNotLoseTheCamera(test *testing.T) {
	for _, value := range []float64{math.NaN(), math.Inf(1)} {
		if lens := orbitAfter(func(feed input.Feed) { feed.SetStick(value, 0) }); !isFinitePoint(lens.Position) {
			test.Errorf("a stick that read %v for a frame left the camera at %v", value, lens.Position)
		}
	}
}
