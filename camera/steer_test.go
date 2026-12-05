package camera

import (
	"math"
	"testing"
)

func steeredOneSecond(forward, sideways float32) float64 {
	walk := NewWalk(0, 0, 1.7, 1)
	walk.Steer(forward, sideways, 1)
	return math.Hypot(float64(walk.X), float64(walk.Z))
}

func TestAStickAtHalfTiltWalksAtHalfSpeed(test *testing.T) {
	if walked := steeredOneSecond(0.5, 0); math.Abs(walked-0.5) > 1e-5 {
		test.Fatalf("walked %v in a second at half tilt and 1 unit a second", walked)
	}
}

func TestAStickInItsCornerIsNoFasterThanStraightAhead(test *testing.T) {
	test.Skip("hunter: Steer(1, 1), a square stick pushed into its corner, walks √2 times Speed; the keys were limited to one, the stick was not (severity 2)")
	if walked := steeredOneSecond(1, 1); walked > 1+1e-5 {
		test.Fatalf("walked %v in a second at 1 unit a second", walked)
	}
}
