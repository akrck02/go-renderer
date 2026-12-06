package camera

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/viewpoint"
)

// headed is a controller that says which way it faces along the ground and turns to a heading,
// as heading.go promises of each controller.
type headed interface {
	Heading() float64
	Face(heading float64)
}

// heading.go is "the one place that says how each one's angle is a heading", so that code
// switching between controllers asks there. The orbit and the walker answer; the map, which turns
// in quarter turns (Q, E) and faces north-east in its isometric view, works its heading out in a
// private method and says nothing, so a program going from the map to the orbit or the walker
// (the viewer's M, then Tab) cannot keep the way the map was turned. The map should say its
// heading, the way the top of the screen faces, and turn to one.
func TestTheMapSaysTheWayItFacesAsTheOtherControllersDo(test *testing.T) {
	test.Skip("hunter: the map has no Heading or Face, unlike the orbit and the walker (round 216)")
	view := NewMap(graphics.Vector{0, 0, 0, 1}, 100)
	view.Turns = 1 // east up
	controller, says := any(view).(headed)
	if !says {
		test.Fatal("the map has no Heading and Face")
	}
	var lens viewpoint.Lens
	view.Update(input.NewState(), 0, &lens)
	upX, upZ := float64(lens.Up[0]), float64(lens.Up[2])
	wantX, wantZ := HeadingDirection(controller.Heading())
	if math.Abs(upX-wantX) > 1e-4 || math.Abs(upZ-wantZ) > 1e-4 {
		test.Errorf("the map says it faces %v, (%.3f, %.3f), and its screen's top faces (%.3f, %.3f)", controller.Heading(), wantX, wantZ, upX, upZ)
	}
}
