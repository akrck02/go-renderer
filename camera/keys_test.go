package camera

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/viewpoint"
)

// afterHolding updates a controller once with some keys held, from a fresh state.
func afterHolding(controller interface {
	Update(*input.State, float64, *viewpoint.Lens)
}, keys ...input.Key) {
	state := input.NewState()
	for _, key := range keys {
		state.Feed().SetKey(key, true)
	}
	var seen viewpoint.Lens
	controller.Update(state, 0.1, &seen)
}

// same tells whether two numbers are equal but for rounding.
func same(first, second float64) bool { return math.Abs(first-second) < 1e-9 }

func TestTheOrbitsKeysTurnTiltAndZoom(test *testing.T) {
	start := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
	cases := []struct {
		keys []input.Key
		want func(orbit *Orbit) bool
	}{
		{[]input.Key{input.KeyLeft}, func(orbit *Orbit) bool { return orbit.Yaw > start.Yaw }},
		{[]input.Key{input.KeyRight}, func(orbit *Orbit) bool { return orbit.Yaw < start.Yaw }},
		{[]input.Key{input.KeyUp}, func(orbit *Orbit) bool { return orbit.Pitch > start.Pitch }},
		{[]input.Key{input.KeyDown}, func(orbit *Orbit) bool { return orbit.Pitch < start.Pitch }},
		{[]input.Key{input.KeyPlus}, func(orbit *Orbit) bool { return orbit.Distance < start.Distance }},
		{[]input.Key{input.KeyMinus}, func(orbit *Orbit) bool { return orbit.Distance > start.Distance }},
		{[]input.Key{input.KeyLeft, input.KeyRight, input.KeyUp, input.KeyDown, input.KeyPlus, input.KeyMinus},
			func(orbit *Orbit) bool {
				return same(orbit.Yaw, start.Yaw) && same(orbit.Pitch, start.Pitch) && same(orbit.Distance, start.Distance)
			}},
	}
	for _, each := range cases {
		orbit := NewOrbit(graphics.Vector{0, 0, 0, 1}, 100)
		afterHolding(orbit, each.keys...)
		if !each.want(orbit) {
			test.Errorf("after %v: yaw %v, pitch %v, distance %v", each.keys, orbit.Yaw, orbit.Pitch, orbit.Distance)
		}
	}
}

func TestTheMapsKeysMoveAndZoomIt(test *testing.T) {
	cases := []struct {
		keys []input.Key
		want func(view *Map) bool
	}{
		{[]input.Key{input.KeyRight}, func(view *Map) bool { return view.Target[0] > 0 && view.Target[2] == 0 }},
		{[]input.Key{input.KeyLeft}, func(view *Map) bool { return view.Target[0] < 0 && view.Target[2] == 0 }},
		{[]input.Key{input.KeyUp}, func(view *Map) bool { return view.Target[2] < 0 && near(view.Target[0], 0) }}, // north is −z
		{[]input.Key{input.KeyDown}, func(view *Map) bool { return view.Target[2] > 0 && near(view.Target[0], 0) }},
		{[]input.Key{input.KeyPlus}, func(view *Map) bool { return view.Span < 100 }},
		{[]input.Key{input.KeyMinus}, func(view *Map) bool { return view.Span > 100 }},
		{[]input.Key{input.KeyLeft, input.KeyRight, input.KeyUp, input.KeyDown, input.KeyPlus, input.KeyMinus},
			func(view *Map) bool {
				return near(view.Target[0], 0) && near(view.Target[2], 0) && same(view.Span, 100)
			}},
	}
	for _, each := range cases {
		view := NewMap(graphics.Vector{0, 0, 0, 1}, 100)
		afterHolding(view, each.keys...)
		if !each.want(view) {
			test.Errorf("after %v: target %v, span %v", each.keys, view.Target, view.Span)
		}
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
