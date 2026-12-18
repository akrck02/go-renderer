package camera

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/viewpoint"
)

func TestSteeringFullAheadWalksNorthAndAFingerToTheRightTurnsRight(test *testing.T) {
	walk := NewWalk(0, 0, 1.7, 2)
	walk.Steer(1, 0, 1) // full ahead for a second, facing -Z
	if math.Abs(float64(walk.Z+2)) > 1e-5 || math.Abs(float64(walk.X)) > 1e-5 {
		test.Fatalf("at %v, %v; want two units towards -Z", walk.X, walk.Z)
	}
	walk.Turn(100, 0)
	if walk.Yaw <= 0 {
		test.Fatal("a finger moving right should turn the walker right")
	}
}

func TestAWalkerStaysPutWhereTheWayIsBlocked(test *testing.T) {
	state := input.NewState()
	state.Feed().SetKey(input.KeyW, true)
	walk := NewWalk(0, 0, 1.7, 1)
	walk.Blocked = func(x, z float32) bool { return z < -0.5 }
	walk.Update(state, 1, &viewpoint.Lens{})
	if walk.X != 0 || walk.Z != 0 {
		test.Fatalf("walked into a wall, to (%v, %v)", walk.X, walk.Z)
	}
}

// Blocked keeps a walker out, not in: one that a rising tide or a wall moved by the program left
// in a blocked place walks out of it, or it would be stranded there.
func TestAWalkerInABlockedPlaceCanWalkOutOfIt(test *testing.T) {
	state := input.NewState()
	state.Feed().SetKey(input.KeyW, true)
	walk := NewWalk(0, 0, 1.7, 1)
	walk.Blocked = func(x, z float32) bool { return z > -10 } // the shore is further than one step ahead
	walk.Update(state, 1, &viewpoint.Lens{})
	if walk.Z >= 0 {
		test.Fatalf("stayed in the blocked place, at (%v, %v)", walk.X, walk.Z)
	}
}

func TestTheWalkersKeysWalkAndTurn(test *testing.T) {
	cases := []struct {
		keys []input.Key
		want func(walk *Walk) bool
	}{
		{[]input.Key{input.KeyW}, func(walk *Walk) bool { return walk.Z < 0 && near(walk.X, 0) }}, // ahead is −z
		{[]input.Key{input.KeyUp}, func(walk *Walk) bool { return walk.Z < 0 && near(walk.X, 0) }},
		{[]input.Key{input.KeyS}, func(walk *Walk) bool { return walk.Z > 0 && near(walk.X, 0) }},
		{[]input.Key{input.KeyD}, func(walk *Walk) bool { return walk.X > 0 && near(walk.Z, 0) }},
		{[]input.Key{input.KeyA}, func(walk *Walk) bool { return walk.X < 0 && near(walk.Z, 0) }},
		{[]input.Key{input.KeyRight}, func(walk *Walk) bool { return walk.Yaw > 0 }},
		{[]input.Key{input.KeyLeft}, func(walk *Walk) bool { return walk.Yaw < 0 }},
		{[]input.Key{input.KeyA, input.KeyD, input.KeyW, input.KeyS, input.KeyLeft, input.KeyRight},
			func(walk *Walk) bool { return near(walk.X, 0) && near(walk.Z, 0) && same(walk.Yaw, 0) }},
	}
	for _, each := range cases {
		walk := NewWalk(0, 0, 2, 10)
		afterHolding(walk, each.keys...)
		if !each.want(walk) {
			test.Errorf("after %v: at (%v, %v), yaw %v", each.keys, walk.X, walk.Z, walk.Yaw)
		}
	}
}

func TestShiftRunsAtTheRunFactor(test *testing.T) {
	walk := NewWalk(0, 0, 2, 1)
	state := input.NewState()
	state.Feed().SetKey(input.KeyW, true)
	state.Feed().SetKey(input.KeyShift, true)
	var lens viewpoint.Lens
	walk.Update(state, 1, &lens)
	if distance := math.Hypot(float64(walk.X), float64(walk.Z)); math.Abs(distance-float64(walk.RunFactor)) > 1e-5 {
		test.Fatalf("a second of running covers %v; want %v", distance, walk.RunFactor)
	}
}

func TestTheWalkerLooksOnlyWhileAButtonIsHeldAndNotPastItsLimits(test *testing.T) {
	walk := NewWalk(0, 0, 2, 1)
	state := input.NewState()
	state.Feed().MoveCursor(0, 0)
	state.Feed().MoveCursor(0, -1e6) // a long drag up
	var lens viewpoint.Lens
	walk.Update(state, 0, &lens)
	if walk.Pitch != 0 {
		test.Fatalf("the walker looked to %v with no button held", walk.Pitch)
	}
	state.Feed().SetButton(input.MouseLeft, true)
	walk.Update(state, 0, &lens)
	if walk.Pitch != 1.3 {
		test.Fatalf("a long drag up looks to %v; want the limit, 1.3", walk.Pitch)
	}
}

func TestTurningPastThePitchLimitStopsAtIt(test *testing.T) {
	walk := NewWalk(0, 0, 2, 1)
	walk.Turn(0, 1e6)
	if walk.Pitch != -WalkPitchLimitRadians {
		test.Fatalf("a long drag down looks to %v", walk.Pitch)
	}
	walk.Turn(0, -1e6)
	if walk.Pitch != WalkPitchLimitRadians {
		test.Fatalf("a long drag up looks to %v", walk.Pitch)
	}
}

func eyeHeightOver(ground GroundFunc) float32 {
	walk := NewWalk(0, 0, 2, 1)
	walk.Ground = ground
	var lens viewpoint.Lens
	walk.Update(nil, 0, &lens)
	return lens.Position[1]
}

func TestTheWalkersEyeIsAboveTheExaggeratedGround(test *testing.T) {
	walk := NewWalk(0, 0, 2, 1)
	walk.Ground, walk.VerticalScale = flatGround(5), 2
	var lens viewpoint.Lens
	walk.Update(nil, 0, &lens)
	if lens.Position[1] != 12 {
		test.Fatalf("the eye is at y = %v; want the ground drawn at 10, plus 2", lens.Position[1])
	}
}

// A valley, or a whole scene placed lower, is ground like any other: the eye stands above it.
func TestTheWalkerStandsOnGroundBelowZero(test *testing.T) {
	walk := NewWalk(0, 0, 2, 1)
	walk.Ground = flatGround(-10)
	var lens viewpoint.Lens
	walk.Update(nil, 0, &lens)
	if lens.Position[1] != -8 {
		test.Fatalf("the eye is at y = %v on ground at -10; want -8", lens.Position[1])
	}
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

// walkedOneSecond walks for one second at one unit a second, as move asks, and gives the distance
// walked.
func walkedOneSecond(move func(walk *Walk)) float64 {
	walk := NewWalk(0, 0, 1.7, 1)
	move(walk)
	return math.Hypot(float64(walk.X), float64(walk.Z))
}

// holding is a second of walking with keys held.
func holding(keys ...input.Key) func(walk *Walk) {
	return func(walk *Walk) {
		state := input.NewState()
		for _, key := range keys {
			state.Feed().SetKey(key, true)
		}
		walk.Update(state, 1, &viewpoint.Lens{})
	}
}

// steering is a second of walking with a stick leaned so far ahead and sideways.
func steering(forward, sideways float32) func(walk *Walk) {
	return func(walk *Walk) { walk.Steer(forward, sideways, 1) }
}

// A walker covers its speed in a second straight ahead, part of it with a stick part way over,
// and no more at an angle: a diagonal is not a shortcut.
func TestAWalkerCoversItsSpeedAheadAndNoMoreAtAnAngle(test *testing.T) {
	for name, each := range map[string]struct {
		move   func(walk *Walk)
		want   float64
		atMost bool
	}{
		"W":                     {holding(input.KeyW), 1, false},
		"W and D":               {holding(input.KeyW, input.KeyD), 1, true},
		"a stick at half tilt":  {steering(0.5, 0), 0.5, false},
		"a stick in its corner": {steering(1, 1), 1, true},
	} {
		walked := walkedOneSecond(each.move)
		if each.atMost && walked > each.want+1e-5 || !each.atMost && math.Abs(walked-each.want) > 1e-5 {
			test.Errorf("%s walked %v in a second at 1 unit a second; want %v", name, walked, each.want)
		}
	}
}

// A walker's lens looks where the walker faces wherever the walker stands: LensHeading, and every
// view built from the lens, read the direction from Position to Target. Fifty kilometres from the
// origin, a target one unit ahead is rounded in float32 by millimetres, turning that direction by
// thousandths of a radian, so a lens a few kilometres out would face a heading the walker does not.
func TestAWalkersLensFacesItsHeadingFarFromTheOrigin(test *testing.T) {
	const toleranceRadians = 1e-4
	worst := 0.0
	for step := range 20 {
		walk := NewWalk(50000, 35000, 1.7, 2)
		walk.Yaw = wrapAngle(float64(step) * 0.31)
		var lens viewpoint.Lens
		walk.Update(nil, 0, &lens)
		turned := math.Abs(wrapAngle(LensHeading(lens) - walk.Heading()))
		worst = max(worst, turned)
	}
	if worst > toleranceRadians {
		test.Errorf("the lens faced up to %v radians away from the walker's heading, want under %v", worst, toleranceRadians)
	}
}
