package camera

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/viewpoint"
)

// Code that hands the way one controller faces to another (the viewer's Tab, from the orbit to
// walking and back) relies on Heading and Face meaning the same for both: what the lens shows.
func TestEveryControllerFacesTheHeadingItIsGiven(test *testing.T) {
	controllers := map[string]interface {
		Face(heading float64)
		Heading() float64
		Update(state *input.State, seconds float64, camera *viewpoint.Lens)
	}{
		"orbit": NewOrbit(graphics.Vector{0, 0, 0, 1}, 10),
		"walk":  NewWalk(0, 0, 1.7, 1),
	}
	for name, controller := range controllers {
		for _, heading := range []float64{0, 0.5, 2, -2.5} {
			controller.Face(heading)
			var lens viewpoint.Lens
			controller.Update(input.NewState(), 0, &lens)
			if looks := LensHeading(lens); math.Abs(wrapAngle(looks-heading)) > 1e-4 {
				test.Errorf("%s facing %v looks along %v", name, heading, looks)
			}
			if got := controller.Heading(); math.Abs(got-heading) > 1e-9 {
				test.Errorf("%s faced %v says it faces %v", name, heading, got)
			}
		}
	}
}

// North is −z and east +x, the rule the sun's azimuth and the map's turns are given in too.
func TestAHeadingIsMeasuredClockwiseFromNorth(test *testing.T) {
	for _, way := range []struct {
		heading, x, z float64
	}{{0, 0, -1}, {math.Pi / 2, 1, 0}, {math.Pi, 0, 1}, {-math.Pi / 2, -1, 0}} {
		x, z := HeadingDirection(way.heading)
		if math.Abs(x-way.x) > 1e-9 || math.Abs(z-way.z) > 1e-9 {
			test.Errorf("heading %v faces (%v, %v); want (%v, %v)", way.heading, x, z, way.x, way.z)
		}
		if back := DirectionHeading(x, z); math.Abs(math.Remainder(back-way.heading, 2*math.Pi)) > 1e-9 {
			test.Errorf("the direction of heading %v reads back as %v", way.heading, back)
		}
	}
}

// The map turns only by quarter turns, so it faces the quarter nearest the heading it is given,
// and says the heading it faces, in its top view and in its isometric one alike.
func TestTheMapFacesTheNearestQuarterTurn(test *testing.T) {
	view := NewMap(graphics.Vector{0, 0, 0, 1}, 100)
	for _, way := range []struct {
		isometric       bool
		heading, facing float64
	}{{false, 0.2, 0}, {false, 1.4, math.Pi / 2}, {false, -1.4, -math.Pi / 2}, {true, 0.9, math.Pi / 4}, {true, 2.2, 3 * math.Pi / 4}} {
		view.Isometric = way.isometric
		view.Face(way.heading)
		if got := view.Heading(); math.Abs(math.Remainder(got-way.facing, 2*math.Pi)) > 1e-9 {
			test.Errorf("isometric %v, asked to face %v: it faces %v; want %v", way.isometric, way.heading, got, way.facing)
		}
	}
}

// A headset's walk turns to a heading as a stick's step turns: around the head, which stays put.
func TestAHeadsetsWalkFacesAHeadingAroundTheHead(test *testing.T) {
	head := graphics.Pose{Position: graphics.Vector{0.5, 1.6, 0.3, 1}, Orientation: graphics.QuaternionAroundY(0.4)}
	rig := viewpoint.Rig{Scale: 1}
	var walk RigWalk
	before := rig.EyePosition(head)
	walk.Face(2, head, &rig)
	if got := walk.Heading(head, &rig); math.Abs(got-2) > 1e-5 {
		test.Errorf("the head looks along %v; want 2", got)
	}
	if after := rig.EyePosition(head); math.Hypot(float64(after[0]-before[0]), float64(after[2]-before[2])) > 1e-5 {
		test.Errorf("the eye moved from %v to %v", before, after)
	}
}

// A lens's heading is where it looks from its position towards its target, its height left out.
func TestALensHeadsWhereItLooksAlongTheGround(test *testing.T) {
	lens := viewpoint.Lens{Position: graphics.Vector{1, 5, 1, 1}, Target: graphics.Vector{4, 0, 1, 1}}
	if heading := LensHeading(lens); math.Abs(heading-math.Pi/2) > 1e-9 {
		test.Fatalf("a lens looking east, down a slope, heads %v; want %v", heading, math.Pi/2)
	}
}

// The map says the way the top of its screen faces, so a program going from the map to the orbit
// or the walker (the viewer's M, then Tab) keeps the way the map was turned.
func TestTheMapsHeadingIsTheWayTheTopOfItsScreenFaces(test *testing.T) {
	view := NewMap(graphics.Vector{0, 0, 0, 1}, 100)
	view.Turns = 1 // east up
	var lens viewpoint.Lens
	view.Update(input.NewState(), 0, &lens)
	upX, upZ := float64(lens.Up[0]), float64(lens.Up[2])
	wantX, wantZ := HeadingDirection(view.Heading())
	if math.Abs(upX-wantX) > 1e-4 || math.Abs(upZ-wantZ) > 1e-4 {
		test.Errorf("the map says it faces %v, (%.3f, %.3f), and its screen's top faces (%.3f, %.3f)", view.Heading(), wantX, wantZ, upX, upZ)
	}
}

// A program shares one lens between its cameras and switches between them (the viewer's walk,
// orbit and map). A walker looks along a direction, with a focus a unit ahead; an orbit and a map
// look at their target. Switched back from walking, the lens's focus must be the orbit's or the
// map's distance again, or a frame's shadows, sized by it, stay the walker's.
func TestSwitchingFromWalkingBringsTheFocusBackToTheTarget(test *testing.T) {
	cameras := map[string]interface {
		Update(*input.State, float64, *viewpoint.Lens)
	}{
		"orbit": NewOrbit(graphics.Vector{0, 0, 0, 1}, 100),
		"map":   NewMap(graphics.Vector{0, 0, 0, 1}, 100),
	}
	for name, looking := range cameras {
		var lens viewpoint.Lens
		NewWalk(30, 40, 1.7, 1).Update(nil, 0, &lens)
		looking.Update(nil, 0, &lens)
		toTarget := lens.Target.Add(graphics.Vector{-lens.Position[0], -lens.Position[1], -lens.Position[2], 0})
		want := math.Sqrt(float64(toTarget.Dot(toTarget)))
		if focus := float64(lens.FocusDistance()); math.Abs(focus-want) > 1e-3*want {
			test.Errorf("after walking, the %s's lens focuses %v ahead, want its target's %v", name, focus, want)
		}
	}
}
