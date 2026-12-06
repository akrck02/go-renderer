package viewer

import (
	"math"
	"testing"
)

// A rectangle frames ground when its corners are finite and each minimum is at most its maximum;
// a point (a single selected spot) still frames, the bounds of nothing and a rectangle with a
// corner past every number do not, so the cameras are never aimed at a point that is not one.
func TestOnlyARectangleOfFiniteGroundIsFramed(test *testing.T) {
	infinity, notANumber := float32(math.Inf(1)), float32(math.NaN())
	cases := []struct {
		name      string
		rectangle [4]float32
		frames    bool
	}{
		{"a field", [4]float32{-10, -10, 10, 10}, true},
		{"a single spot", [4]float32{5, 5, 5, 5}, true},
		{"the bounds of nothing", [4]float32{infinity, infinity, -infinity, -infinity}, false},
		{"inverted along x only", [4]float32{10, 0, -10, 10}, false},
		{"an endless side", [4]float32{-infinity, 0, 10, 10}, false},
		{"a corner not a number", [4]float32{notANumber, 0, 10, 10}, false},
	}
	for _, each := range cases {
		if frames := framesGround(&each.rectangle); frames != each.frames {
			test.Errorf("%s: frames %v, want %v", each.name, frames, each.frames)
		}
	}
}
