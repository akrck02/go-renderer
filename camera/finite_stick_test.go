package camera

import (
	"math"
	"testing"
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
