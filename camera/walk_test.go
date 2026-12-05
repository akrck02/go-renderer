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

// A walker's eye stands on the ground as it is drawn, stretched by the vertical exaggeration.
func TestAWalkerStandsOnTheExaggeratedGround(test *testing.T) {
	walk := NewWalk(0, 0, 2, 1)
	walk.Ground = func(x, z float32) (float32, bool) { return 10, true }
	walk.VerticalScale = 3
	lens := Lens{}
	walk.Update(nil, 0, &lens)
	if lens.Position[1] != 32 {
		test.Errorf("the eye is at %v, want 32: ground 10 three times higher, and 2 above it", lens.Position[1])
	}
}

// Looking with the mouse and with a finger (Turn) stop at the same height, short of straight up.
func TestTheMouseAndAFingerLookNoFurtherUpThanTheLimit(test *testing.T) {
	byFinger := NewWalk(0, 0, 1.7, 1)
	byFinger.Turn(0, -1e6)
	byMouse := NewWalk(0, 0, 1.7, 1)
	state := input.NewState()
	state.Feed().SetButton(input.MouseLeft, true)
	state.Feed().MoveCursor(0, 0)
	state.Feed().MoveCursor(0, -1e6)
	byMouse.Update(state, 0, &Lens{})
	if byFinger.Pitch != walkPitchLimitRadians || byMouse.Pitch != walkPitchLimitRadians {
		test.Errorf("pitch by finger %v, by mouse %v; want both %v", byFinger.Pitch, byMouse.Pitch, walkPitchLimitRadians)
	}
}
