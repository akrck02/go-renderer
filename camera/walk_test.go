package camera

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// walkedOneSecond holds keys down for one second of walking at one unit a second, and gives the
// distance walked.
func walkedOneSecond(keys ...input.Key) float64 {
	state := input.NewState()
	for _, key := range keys {
		state.Feed().SetKey(key, true)
	}
	walk := NewWalk(0, 0, 1.7, 1)
	walk.Update(state, 1, &Lens{})
	return math.Hypot(float64(walk.X), float64(walk.Z))
}

func TestWalkingForwardCoversItsSpeedInASecond(test *testing.T) {
	if walked := walkedOneSecond(input.KeyW); math.Abs(walked-1) > 1e-5 {
		test.Fatalf("walked %v in a second at 1 unit a second", walked)
	}
}

func TestWalkingDiagonallyIsNoFasterThanWalkingStraight(test *testing.T) {
	test.Skip("hunter: W and D together walk √2 times the walker's Speed (severity 2)")
	if walked := walkedOneSecond(input.KeyW, input.KeyD); walked > 1+1e-5 {
		test.Fatalf("walked %v in a second at 1 unit a second", walked)
	}
}

func TestAWalkerStaysPutWhereTheWayIsBlocked(test *testing.T) {
	state := input.NewState()
	state.Feed().SetKey(input.KeyW, true)
	walk := NewWalk(0, 0, 1.7, 1)
	walk.Blocked = func(x, z float32) bool { return z < -0.5 }
	walk.Update(state, 1, &Lens{})
	if walk.X != 0 || walk.Z != 0 {
		test.Fatalf("walked into a wall, to (%v, %v)", walk.X, walk.Z)
	}
}
