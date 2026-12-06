package viewer

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/scene/sample"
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

// I and K hold the sun between its lowest and highest elevations, however long they are held.
func TestTheSunStopsAtItsHighestAndLowest(test *testing.T) {
	world := sample.Island()
	session, app := openViewer(test, world)
	hold := func(key input.Key) float64 {
		app.Input.Feed().SetKey(key, true)
		for range 300 { // five seconds, more than the whole range takes
			stepOnce(test, session, app)
		}
		app.Input.Feed().SetKey(key, false)
		stepOnce(test, session, app)
		_, elevation := sunAnglesFromDirection(world.Environment.SunDirection)
		return elevation
	}
	const tolerance = 1e-5
	if highest := hold(input.KeyI); math.Abs(highest-highestSunElevation) > tolerance {
		test.Errorf("held up, the sun stops at %v; want %v", highest, highestSunElevation)
	}
	if lowest := hold(input.KeyK); math.Abs(lowest-lowestSunElevation) > tolerance {
		test.Errorf("held down, the sun stops at %v; want %v", lowest, lowestSunElevation)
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
