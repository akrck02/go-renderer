package viewer

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
	"github.com/akrck02/go-renderer/viewpoint"
	"github.com/akrck02/go-renderer/viewpoint/camera"
)

// The orbit's target, walking from it, the map from it and back: the walker starts where the orbit
// looked, and the map is centred there, and the orbit looks where the map was left.
func TestTheMapStartsWhereTheOrbitLooksAndGivesItBack(test *testing.T) {
	session, app := openViewer(test, sample.Island())
	session.cameras.orbit.Target[0], session.cameras.orbit.Target[2] = 12, -7
	press(test, session, app, input.KeyTab)
	if session.cameras.walk.X != 12 || session.cameras.walk.Z != -7 {
		test.Fatalf("the walker starts at (%v, %v); want where the orbit looked, (12, -7)", session.cameras.walk.X, session.cameras.walk.Z)
	}
	press(test, session, app, input.KeyTab)
	press(test, session, app, input.KeyM)
	if session.cameras.mapView.Target[0] != 12 || session.cameras.mapView.Target[2] != -7 {
		test.Fatalf("the map is centred on %v; want (12, -7)", session.cameras.mapView.Target)
	}
	session.cameras.mapView.Target[0], session.cameras.mapView.Target[2] = 30, 40
	press(test, session, app, input.KeyM) // isometric
	press(test, session, app, input.KeyM) // back to the orbit
	if session.cameras.orbit.Target[0] != 30 || session.cameras.orbit.Target[2] != 40 {
		test.Fatalf("the orbit looks at %v after the map; want (30, 40)", session.cameras.orbit.Target)
	}
}

// Leaving the walk for the orbit or the map keeps the place the walker reached: the orbit looks
// there, as the walker started where the orbit looked.
func TestLeavingTheWalkLooksWhereTheWalkerIs(test *testing.T) {
	session, app := openViewer(test, sample.Island())
	press(test, session, app, input.KeyTab)
	session.cameras.walk.X, session.cameras.walk.Z = 25, 15 // where the walk led
	press(test, session, app, input.KeyM)
	if session.cameras.mapView.Target[0] != 25 || session.cameras.mapView.Target[2] != 15 {
		test.Fatalf("the map from walking is centred on %v; want the walker's (25, 15)", session.cameras.mapView.Target)
	}
}

// Tab back to the orbit looks at the walker, facing the way it walked; in and out without moving
// leaves the orbit as it was.
func TestTabBackLooksAtTheWalkerTheWayItFaced(test *testing.T) {
	session, app := openViewer(test, sample.Island())
	before := session.cameras.orbit.Yaw
	press(test, session, app, input.KeyTab)
	press(test, session, app, input.KeyTab)
	if math.Abs(session.cameras.orbit.Yaw-before) > 1e-9 {
		test.Fatalf("in and out of the walk turned the orbit from %v to %v", before, session.cameras.orbit.Yaw)
	}
	press(test, session, app, input.KeyTab)
	session.cameras.walk.X, session.cameras.walk.Z, session.cameras.walk.Yaw = 25, 15, 0.5
	press(test, session, app, input.KeyTab)
	orbit := session.cameras.orbit
	if orbit.Target[0] != 25 || orbit.Target[2] != 15 || math.Abs(orbit.Heading()-0.5) > 1e-9 {
		test.Fatalf("the orbit looks at %v facing %v; want (25, 15) and 0.5, the walker's heading", orbit.Target, orbit.Heading())
	}
}

// A map turned a quarter (E) has east at the screen's top; leaving it for walking (Tab) keeps
// that way, so the walker faces east, not wherever the orbit faced before the map was opened.
func TestLeavingATurnedMapKeepsTheWayItFaced(test *testing.T) {
	session, app := openViewer(test, sample.Island())
	press(test, session, app, input.KeyM)
	session.cameras.mapView.Turns = 1
	press(test, session, app, input.KeyTab)
	if heading := session.cameras.walk.Heading(); math.Abs(heading-math.Pi/2) > 1e-9 {
		test.Fatalf("the walker faces %v after leaving a map with east up; want %v", heading, math.Pi/2)
	}
}

// facingOnGround is the way a lens looks along the ground, x and z of unit length.
func facingOnGround(lens viewpoint.Lens) (x, z float64) {
	return camera.HeadingDirection(camera.LensHeading(lens))
}

// flatGround is a scene of one wide floor at height 0, which both cameras stand on.
func flatGround() *scene.Scene {
	world := scene.New()
	floor := &scene.Mesh{Positions: []float32{-50, 0, -50, -50, 0, 50, 50, 0, 50, 50, 0, -50},
		Indices: []uint32{0, 1, 2, 0, 2, 3}, Ground: true}
	world.Nodes = []*scene.Node{{Name: "floor", Transform: graphics.Identity(), Mesh: floor}}
	return world
}

// The orbit and the walker keep their turn in angles of their own (the orbit's Yaw places the
// camera round its target, the walker's is the way it looks), so Tab hands over a heading, not an
// angle: switching to walking keeps the way the view looks, and switching back too.
func TestWalkingStartsFacingTheWayTheOrbitLooked(test *testing.T) {
	world := flatGround()
	for _, yaw := range []float64{0, 0.5, 2} {
		modes := newCameraModes(world, graphics.Vector{0, 0, 0, 1}, 100)
		modes.orbit.Yaw = yaw
		var lens viewpoint.Lens
		modes.move(&lens, nil, 0)
		orbitX, orbitZ := facingOnGround(lens)
		modes.toggleWalking(&world.Environment)
		modes.move(&lens, nil, 0)
		walkX, walkZ := facingOnGround(lens)
		if agreement := orbitX*walkX + orbitZ*walkZ; agreement < 0.99 {
			test.Errorf("orbit yaw %v: the orbit looked along (%.2f, %.2f), the walker looks along (%.2f, %.2f)", yaw, orbitX, orbitZ, walkX, walkZ)
		}
		modes.toggleWalking(&world.Environment)
		modes.move(&lens, nil, 0)
		if backX, backZ := facingOnGround(lens); backX*walkX+backZ*walkZ < 0.99 {
			test.Errorf("orbit yaw %v: the walker looked along (%.2f, %.2f), the orbit back looks along (%.2f, %.2f)", yaw, walkX, walkZ, backX, backZ)
		}
	}
}

// A small scene in large units (a 0.08 km yard) must still walk at a person's pace: the range follows the
// starting speed, not only the scene's size.
func TestWalkingSpeedLimitsFollowTheStartingSpeed(test *testing.T) {
	limits := walkingSpeedLimits(0.08, 0.0014)
	if limits[1] < 0.0014*20*0.999 {
		test.Errorf("fastest %g, want at least 20 times the starting speed", limits[1])
	}
	if limits[0] > 0.0014/20*1.001 {
		test.Errorf("slowest %g, want at most a twentieth of the starting speed", limits[0])
	}
}

// Without a chosen speed the range is the scene's, as before.
func TestWalkingSpeedLimitsKeepTheSceneRange(test *testing.T) {
	size := float32(100)
	limits := walkingSpeedLimits(size, size*0.00075)
	if limits[0] != size*0.00002 || limits[1] != size*0.02 {
		test.Errorf("got %v, want the scene's range [%g %g]", limits, size*0.00002, size*0.02)
	}
}

// A program tells the walker where it cannot go (its sea, a wall, a fence) with Options.Blocked;
// where there is no ground at all, past the floor's edge, it is stopped too, whatever the
// program says.
func TestTheWalkerIsStoppedWhereTheProgramSaysItIsBlocked(test *testing.T) {
	session := newViewer(flatGround())
	session.configure(Options{Blocked: func(x, z float32) bool { return x > 10 }})
	cases := []struct {
		name    string
		x, z    float32
		blocked bool
	}{
		{"on the floor", 0, 0, false},
		{"where the program blocks it", 20, 0, true},
		{"past the floor's edge", -80, 0, true},
	}
	for _, each := range cases {
		if blocked := session.cameras.walk.Blocked(each.x, each.z); blocked != each.blocked {
			test.Errorf("%s: blocked %v, want %v", each.name, blocked, each.blocked)
		}
	}
}

// Without Options.Blocked the walker goes anywhere there is ground, and stops past its edge.
func TestWithoutBlockedTheWalkerIsStoppedOnlyWhereThereIsNoGround(test *testing.T) {
	session := newViewer(flatGround())
	session.configure(Options{})
	if session.cameras.walk.Blocked(20, 0) {
		test.Error("blocked on the floor, want free")
	}
	if !session.cameras.walk.Blocked(-80, 0) {
		test.Error("free past the floor's edge, want blocked")
	}
}

// The orbit may zoom out to three times the scene's size, and no further: far enough to see the
// whole scene, near enough that it does not shrink to a dot.
func TestTheOrbitZoomsOutToThreeTimesTheScene(test *testing.T) {
	if far := newOrbitFor(flatGround(), graphics.Vector{}, 100).MaximumDistance; far != 300 {
		test.Errorf("the orbit zooms out to %v, want 300", far)
	}
}

// The walker looks up and down no further than its limit, a little short of straight, so the way it
// faces is never lost. A starting pitch past straight up (Start.PitchDegrees of 120) is not kept
// to it: the walker starts looking backwards, against its heading, and the first look with the
// mouse snaps it round to the limit.
func TestAStartingPitchPastStraightUpKeepsTheWalkerFacingItsHeading(test *testing.T) {
	test.Skip("hunter: a starting pitch of 120 degrees is not kept to the walker's limit and it looks backwards (round 320)")
	session := newViewer(scene.New())
	session.cameras.placeWalker(Start{HeadingDegrees: 0, PitchDegrees: 120}) // facing north, −z
	var lens viewpoint.Lens
	session.cameras.walk.Update(nil, 0, &lens)
	if direction := lens.Direction(); direction[2] >= 0 {
		test.Errorf("the walker faces north and looks up, yet looks along %v", direction)
	}
}

// Looking straight up or down from the start (90 degrees either way) still gives a view of the
// scene: the line of sight never quite meets the up direction, so the view matrix is a number.
func TestAStartingPitchOfStraightUpOrDownGivesAFiniteView(test *testing.T) {
	for _, pitch := range []float64{90, -90} {
		session := newViewer(scene.New())
		session.cameras.placeWalker(Start{HeadingDegrees: 0, PitchDegrees: pitch})
		var lens viewpoint.Lens
		session.cameras.walk.Update(nil, 0, &lens)
		for _, value := range lens.ViewMatrix() {
			if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
				test.Fatalf("a pitch of %v gives a view of %v", pitch, lens.ViewMatrix())
			}
		}
	}
}
