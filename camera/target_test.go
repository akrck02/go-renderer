package camera

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/viewpoint"
)

// slope is ground that rises one unit for each unit of x, and is missing west of x = 0.
func slope(x, z float32) (float32, bool) { return x, x >= 0 }

func TestTheOrbitAndTheMapKeepTheirTargetInsideItsLimitsAndOnTheGround(test *testing.T) {
	limits := [4]float32{0, 10, -5, 5}
	cases := []struct {
		target, want graphics.Vector
	}{
		{graphics.Vector{20, 0, 9, 1}, graphics.Vector{10, 20, 5, 1}}, // pulled back inside, on the doubled ground
		{graphics.Vector{4, 7, -1, 1}, graphics.Vector{4, 8, -1, 1}},  // inside: only lifted to the ground
		{graphics.Vector{-3, 7, -9, 1}, graphics.Vector{0, 0, -5, 1}}, // pulled back to the edge, where the ground is 0
	}
	for _, each := range cases {
		orbit := NewOrbit(each.target, 10)
		orbit.TargetLimits, orbit.Ground, orbit.VerticalScale = limits, slope, 2
		view := NewMap(each.target, 10)
		view.TargetLimits, view.Ground, view.VerticalScale = limits, slope, 2
		var seen viewpoint.Lens
		orbit.Update(nil, 0, &seen)
		view.Update(nil, 0, &seen)
		if orbit.Target != each.want || view.Target != each.want {
			test.Errorf("target %v: orbit %v, map %v, want %v", each.target, orbit.Target, view.Target, each.want)
		}
	}
}

func TestAControllerWithoutLimitsOrGroundLeavesItsTargetWhereItIs(test *testing.T) {
	target := graphics.Vector{-30, -4, 50, 1}
	orbit, view := NewOrbit(target, 10), NewMap(target, 10)
	var seen viewpoint.Lens
	orbit.Update(nil, 0, &seen)
	view.Update(nil, 0, &seen)
	if orbit.Target != target || view.Target != target {
		test.Errorf("orbit %v, map %v, want %v untouched", orbit.Target, view.Target, target)
	}
}

func TestTheTargetStaysWhereTheGroundIsMissing(test *testing.T) {
	missing := func(x, z float32) (float32, bool) { return 99, false }
	got := targetOnGround(graphics.Vector{1, 6, 2, 1}, [4]float32{}, missing, 1)
	if got != (graphics.Vector{1, 6, 2, 1}) {
		test.Errorf("target %v, want its height kept where there is no ground", got)
	}
}
