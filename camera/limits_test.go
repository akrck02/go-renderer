package camera

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
)

// These lock in the limits and ground following the controllers keep, before they are taken apart.

func flatGround(height float32) GroundFunc {
	return func(x, z float32) (float32, bool) { return height, true }
}

func TestTheOrbitKeepsItsTiltAndDistanceWithinTheirLimits(test *testing.T) {
	orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
	var lens Lens
	for _, wild := range []struct{ pitch, distance float64 }{{-3, 1e-9}, {3, 1e9}} {
		orbit.Pitch, orbit.Distance = wild.pitch, wild.distance
		orbit.Update(nil, 0, &lens)
		if orbit.Pitch < 0.02 || orbit.Pitch > 1.55 || orbit.Distance < orbit.MinimumDistance || orbit.Distance > orbit.MaximumDistance {
			test.Fatalf("pitch %v and distance %v after asking for %+v", orbit.Pitch, orbit.Distance, wild)
		}
	}
}

func TestTheOrbitsCameraStaysAboveTheExaggeratedGround(test *testing.T) {
	orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
	orbit.Ground, orbit.VerticalScale, orbit.GroundClearance = flatGround(10), 3, 1
	orbit.Pitch = 0.02 // nearly level: the camera would be at the target's height
	var lens Lens
	orbit.Update(nil, 0, &lens)
	if lens.Position[1] < 31-0.001 {
		test.Fatalf("the camera is at y = %v, under the ground drawn at 30 plus its clearance", lens.Position[1])
	}
}

func TestScrollingUpComesCloserAndTheMapsSpanKeepsItsLimits(test *testing.T) {
	orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
	before := orbit.Distance
	state := input.NewState()
	state.Feed().AddScroll(1)
	var lens Lens
	orbit.Update(state, 0, &lens)
	if orbit.Distance >= before {
		test.Fatalf("scrolling up took the orbit from %v to %v", before, orbit.Distance)
	}
	view := NewMap(graphics.Vector{0, 0, 0, 1}, 100)
	state.Feed().EndFrame()
	state.Feed().AddScroll(-1000)
	view.Update(state, 0, &lens)
	if view.Span != view.MaximumSpan || lens.OrthographicHeight != float32(view.MaximumSpan) {
		test.Fatalf("the map's span is %v after zooming far out; want its widest, %v", view.Span, view.MaximumSpan)
	}
}

func TestTheWalkerLooksOnlyWhileAButtonIsHeldAndNotPastItsLimits(test *testing.T) {
	walk := NewWalk(0, 0, 2, 1)
	state := input.NewState()
	state.Feed().MoveCursor(0, 0)
	state.Feed().MoveCursor(0, -1e6) // a long drag up
	var lens Lens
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

func TestShiftRunsAtTheRunFactor(test *testing.T) {
	walk := NewWalk(0, 0, 2, 1)
	state := input.NewState()
	state.Feed().SetKey(input.KeyW, true)
	state.Feed().SetKey(input.KeyShift, true)
	var lens Lens
	walk.Update(state, 1, &lens)
	if distance := math.Hypot(float64(walk.X), float64(walk.Z)); math.Abs(distance-float64(walk.RunFactor)) > 1e-5 {
		test.Fatalf("a second of running covers %v; want %v", distance, walk.RunFactor)
	}
}

func TestTheWalkersEyeIsAboveTheExaggeratedGround(test *testing.T) {
	walk := NewWalk(0, 0, 2, 1)
	walk.Ground, walk.VerticalScale = flatGround(5), 2
	var lens Lens
	walk.Update(nil, 0, &lens)
	if lens.Position[1] != 12 {
		test.Fatalf("the eye is at y = %v; want the ground drawn at 10, plus 2", lens.Position[1])
	}
}

func TestTheWalkerStandsOnGroundBelowZero(test *testing.T) {
	test.Skip("hunter: Walk's groundUnderFeet starts its highest sample at 0, so on ground below zero (a valley, a polder, a scene placed lower) the walker floats at its eye height above y = 0, not above the ground (severity 2)")
	walk := NewWalk(0, 0, 2, 1)
	walk.Ground = flatGround(-10)
	var lens Lens
	walk.Update(nil, 0, &lens)
	if lens.Position[1] != -8 {
		test.Fatalf("the eye is at y = %v on ground at -10; want -8", lens.Position[1])
	}
}
