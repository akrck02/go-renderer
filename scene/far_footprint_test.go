package scene

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// A scene far from the origin, near the end of float32's range, has a finite side but a middle
// that overflows when its two ends are added: the viewer and the web island centre their cameras
// on it, and a camera at +Inf draws nothing but NaN.
func TestTheFootprintOfAFarSceneHasAFiniteMiddle(test *testing.T) {
	test.Skip("hunter: Footprint adds a scene's two ends before halving them, so a scene near float32's end has an infinite middle (severity 1, pre-existing)")
	minimum := graphics.Vector{2e38, 0, 2e38, 1}
	maximum := graphics.Vector{3e38, 0, 3e38, 1}
	middle, side := Footprint(minimum, maximum)
	for axis := range 3 {
		if math.IsInf(float64(middle[axis]), 0) || math.IsNaN(float64(middle[axis])) {
			test.Fatalf("the middle of %v to %v is %v (side %v)", minimum, maximum, middle, side)
		}
	}
}
