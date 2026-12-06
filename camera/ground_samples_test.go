package camera

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/viewpoint"
)

// These lock in how the controllers read the ground and turn, after the camera round.

func TestNoGroundFunctionFindsNoGroundAndAZeroScaleIsOne(test *testing.T) {
	var none GroundFunc
	if _, found := none.scaledHeight(0, 0, 2); found {
		test.Fatal("a nil ground found ground")
	}
	if height, found := flatGround(5).scaledHeight(0, 0, 0); !found || height != 5 {
		test.Fatalf("got %v, %v; want 5 with a vertical scale of 0", height, found)
	}
}

func eyeHeightOver(ground GroundFunc) float32 {
	walk := NewWalk(0, 0, 2, 1)
	walk.Ground = ground
	var lens viewpoint.Lens
	walk.Update(nil, 0, &lens)
	return lens.Position[1]
}

func TestTheWalkerStandsAtZeroWhereNoSampleFindsGround(test *testing.T) {
	nowhere := func(x, z float32) (float32, bool) { return 99, false }
	if without, missing := eyeHeightOver(nil), eyeHeightOver(nowhere); without != 2 || missing != 2 {
		test.Fatalf("the eye is at %v with no ground and %v where every sample misses; want 2", without, missing)
	}
}

func TestTheWalkerStandsOnTheGroundALaterSampleFinds(test *testing.T) {
	eastOnly := func(x, z float32) (float32, bool) { return -5, x > 0 } // the sample under the feet misses
	if eye := eyeHeightOver(eastOnly); eye != -3 {
		test.Fatalf("the eye is at %v; want -3, above the ground found beside the feet", eye)
	}
}

func TestTurningPastThePitchLimitStopsAtIt(test *testing.T) {
	walk := NewWalk(0, 0, 2, 1)
	walk.Turn(0, 1e6)
	if walk.Pitch != -walkPitchLimitRadians {
		test.Fatalf("a long drag down looks to %v", walk.Pitch)
	}
	walk.Turn(0, -1e6)
	if walk.Pitch != walkPitchLimitRadians {
		test.Fatalf("a long drag up looks to %v", walk.Pitch)
	}
}

func TestTheArrowsTurnTheOrbitAndTheWalkerAtTheSameSpeed(test *testing.T) {
	const seconds = 0.5
	state := input.NewState()
	state.Feed().SetKey(input.KeyRight, true)
	var lens viewpoint.Lens
	orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
	walk := NewWalk(0, 0, 2, 1)
	orbitBefore, walkBefore := orbit.Yaw, walk.Yaw
	orbit.Update(state, seconds, &lens)
	walk.Update(state, seconds, &lens)
	orbitTurn, walkTurn := math.Abs(orbit.Yaw-orbitBefore), math.Abs(walk.Yaw-walkBefore)
	if math.Abs(orbitTurn-0.8) > 1e-9 || math.Abs(walkTurn-0.8) > 1e-9 {
		test.Fatalf("half a second of the right arrow turns the orbit %v and the walker %v; want 0.8 each", orbitTurn, walkTurn)
	}
}
