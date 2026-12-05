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
	session.orbit.Target[0], session.orbit.Target[2] = 12, -7
	press(test, session, app, input.KeyTab)
	if session.walk.X != 12 || session.walk.Z != -7 {
		test.Fatalf("the walker starts at (%v, %v); want where the orbit looked, (12, -7)", session.walk.X, session.walk.Z)
	}
	press(test, session, app, input.KeyTab)
	press(test, session, app, input.KeyM)
	if session.mapView.Target[0] != 12 || session.mapView.Target[2] != -7 {
		test.Fatalf("the map is centred on %v; want (12, -7)", session.mapView.Target)
	}
	session.mapView.Target[0], session.mapView.Target[2] = 30, 40
	press(test, session, app, input.KeyM) // isometric
	press(test, session, app, input.KeyM) // back to the orbit
	if session.orbit.Target[0] != 30 || session.orbit.Target[2] != 40 {
		test.Fatalf("the orbit looks at %v after the map; want (30, 40)", session.orbit.Target)
	}
}

// Leaving the walk for the orbit or the map keeps the place the walker reached: the orbit looks
// there, as the walker started where the orbit looked.
func TestLeavingTheWalkLooksWhereTheWalkerIs(test *testing.T) {
	session, app := openViewer(test, sample.Island())
	press(test, session, app, input.KeyTab)
	session.walk.X, session.walk.Z = 25, 15 // where the walk led
	press(test, session, app, input.KeyM)
	if session.mapView.Target[0] != 25 || session.mapView.Target[2] != 15 {
		test.Fatalf("the map from walking is centred on %v; want the walker's (25, 15)", session.mapView.Target)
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
	before := session.orbit.Yaw
	press(test, session, app, input.KeyTab)
	press(test, session, app, input.KeyTab)
	if math.Abs(session.orbit.Yaw-before) > 1e-9 {
		test.Fatalf("in and out of the walk turned the orbit from %v to %v", before, session.orbit.Yaw)
	}
	press(test, session, app, input.KeyTab)
	session.walk.X, session.walk.Z, session.walk.Yaw = 25, 15, 0.5
	press(test, session, app, input.KeyTab)
	if session.orbit.Target[0] != 25 || session.orbit.Target[2] != 15 || session.orbit.Yaw != math.Pi-0.5 {
		test.Fatalf("the orbit looks at %v with yaw %v; want (25, 15) and %v", session.orbit.Target, session.orbit.Yaw, math.Pi-0.5)
	}
}
