package camera

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
)

// Hunter q, round 114: c50 keeps the orbit's target where it was when a drag would send it past
// float32's range, and ignores a gesture with a part that is not a number. A gesture whose parts
// are all numbers, but huge (a finger read at 1e300 for a frame), takes neither guard.

// Two fingers whose middle jumps to 1e300 for a frame leave the orbit somewhere, as a drag of
// 1e300 does.
func TestAHugeButFiniteGestureDoesNotLoseTheOrbit(test *testing.T) {
	test.Skip("hunter: Orbit.Gesture sets the target from a finite but huge pan (fingers' middle at 1e300) without isFiniteOnGround, so the target goes to infinity and the camera is lost from then on, as a drag was before c50 (severity 1, pre-existing)")
	orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
	orbit.Gesture(input.Gesture{Spread: 1, PanX: 1e300, CenterX: 1e300, CenterY: 300}, 800, 600)
	var lens Lens
	orbit.Update(nil, 1.0/60, &lens)
	if !isFinitePoint(lens.Position) || !isFinitePoint(lens.Target) {
		test.Errorf("after the gesture the orbit is at %v looking at %v", lens.Position, lens.Target)
	}
}
