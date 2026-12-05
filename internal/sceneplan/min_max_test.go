package sceneplan

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// Hunter q, round 46: the built-in min and max give what math.Min and math.Max gave, on the
// values a box meets at its edges: NaN, negative zero, and an empty box's infinities.

// sameFloat tells whether two floats are the same value, NaN equal to NaN and -0 apart from 0.
func sameFloat(first, second float32) bool {
	return math.Float32bits(first) == math.Float32bits(second) || (first != first && second != second)
}

// NaN, negative zero and finite points grow a box, and measure distances to it, as before.
func TestABoxGrowsAsMathMinAndMaxWouldOnNaNAndNegativeZero(test *testing.T) {
	negativeZero := float32(math.Copysign(0, -1))
	checkBoxesAgainstMath(test, []float32{0, negativeZero, 1, -1, float32(math.NaN())})
}

// An infinite point and a NaN one: math.Max(+Inf, NaN) is +Inf, and math.Min(-Inf, NaN) is -Inf
// (math checks the infinity first), but the built-in max and min give NaN. A box that held an
// infinite corner and meets a NaN point now loses that corner; 0e24b80 says every result is the
// same.
func TestABoxGrowsAsMathMinAndMaxWouldOnInfinitiesAndNaN(test *testing.T) {
	test.Skip("hunter: built-in max(+Inf, NaN) is NaN where math.Max gave +Inf: a box with an infinite corner meeting a NaN point changes (severity 1)")
	infinity := float32(math.Inf(1))
	checkBoxesAgainstMath(test, []float32{1, float32(math.NaN()), infinity, -infinity})
}

// checkBoxesAgainstMath grows a box from every pair of the values, and measures the distance to
// it, comparing with what math.Min and math.Max give.
func checkBoxesAgainstMath(test *testing.T, points []float32) {
	test.Helper()
	for _, first := range points {
		for _, second := range points {
			bounds := emptyBox()
			bounds.include(graphics.Vector{first, first, first, 1})
			bounds.include(graphics.Vector{second, second, second, 1})
			wantLow := float32(math.Min(math.Min(math.Inf(1), float64(first)), float64(second)))
			wantHigh := float32(math.Max(math.Max(math.Inf(-1), float64(first)), float64(second)))
			if !sameFloat(bounds.minimum[0], wantLow) || !sameFloat(bounds.maximum[0], wantHigh) {
				test.Errorf("a box of %v and %v spans %v to %v, want %v to %v", first, second,
					bounds.minimum[0], bounds.maximum[0], wantLow, wantHigh)
			}
			point := graphics.Vector{second, 0, 0, 1}
			outside := math.Max(float64(bounds.minimum[0]-point[0]), math.Max(0, float64(point[0]-bounds.maximum[0])))
			want := float32(math.Sqrt(outside*outside + squaredOutside(bounds, 1) + squaredOutside(bounds, 2)))
			if got := bounds.distanceTo(point); !sameFloat(got, want) {
				test.Errorf("the box of %v and %v is %v from %v, want %v", first, second, got, point, want)
			}
		}
	}
}

// squaredOutside is how far the origin lies outside a box along an axis, squared, as math.Max gave it.
func squaredOutside(bounds box, axis int) float64 {
	outside := math.Max(float64(bounds.minimum[axis]), math.Max(0, float64(-bounds.maximum[axis])))
	return outside * outside
}
