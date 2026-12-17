package viewer

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
)

const angleTolerance = 1e-5

func TestTheSunsAnglesComeBackFromItsDirection(test *testing.T) {
	for _, angles := range [][2]float64{{0, 0.5}, {1, 0.2}, {-2, 1.2}, {3, -0.3}} {
		azimuth, elevation := sunAnglesFromDirection(sunDirectionFromAngles(angles[0], angles[1]))
		if math.Abs(azimuth-angles[0]) > 1e-5 || math.Abs(elevation-angles[1]) > 1e-5 {
			test.Errorf("angles %v came back as %v, %v", angles, azimuth, elevation)
		}
	}
}

// N twice must give back the day the user had, not a fixed one.
func TestNightAndBackReturnsTheSunToItsDayElevation(test *testing.T) {
	environment := scene.Environment{}
	control := newSunControl(&environment)
	control.place(&environment, 90, 40)

	control.toggleNight(&environment)
	if _, elevation := sunAnglesFromDirection(environment.SunDirection); elevation >= 0 {
		test.Fatalf("at night the sun is at %v radians, want below the horizon", elevation)
	}
	control.toggleNight(&environment)
	_, elevation := sunAnglesFromDirection(environment.SunDirection)
	if math.Abs(elevation-40*radiansPerDegree) > angleTolerance {
		test.Errorf("back to day the sun is at %v radians, want %v", elevation, 40*radiansPerDegree)
	}
}

// The -sun-azimuth and -sun-elevation options may be given alone: the other angle stays.
func TestPlacingTheSunWithOneAngleKeepsTheOther(test *testing.T) {
	environment := scene.Environment{}
	control := newSunControl(&environment)
	control.place(&environment, 90, 30)

	control.place(&environment, math.NaN(), 60)
	azimuth, elevation := sunAnglesFromDirection(environment.SunDirection)
	if math.Abs(azimuth-90*radiansPerDegree) > angleTolerance || math.Abs(elevation-60*radiansPerDegree) > angleTolerance {
		test.Errorf("the sun is at azimuth %v, elevation %v radians; want %v, %v",
			azimuth, elevation, 90*radiansPerDegree, 60*radiansPerDegree)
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

// A scene that starts at night has no day to go back to: N brings its sun up above the horizon
// all the same, rather than leaving it where the night put it.
func TestNAtTheStartOfANightBringsTheSunUp(test *testing.T) {
	environment := scene.Environment{SunDirection: sunDirectionFromAngles(0, -30*radiansPerDegree)}
	night := newSunControl(&environment)
	night.toggleNight(&environment)
	if _, elevation := sunAnglesFromDirection(environment.SunDirection); !(elevation > 0) {
		test.Errorf("N at the start of a night left the sun at %v radians, want it above the horizon", elevation)
	}
}

// J and L turn the sun around the sky, each its own way, while they are held.
func TestJAndLTurnTheSunAround(test *testing.T) {
	world := sample.Island()
	session, app := openViewer(test, world)
	turnedBy := func(key input.Key) float64 {
		before, _ := sunAnglesFromDirection(world.Environment.SunDirection)
		app.Input.Feed().SetKey(key, true)
		stepOnce(test, session, app)
		app.Input.Feed().SetKey(key, false)
		stepOnce(test, session, app)
		after, _ := sunAnglesFromDirection(world.Environment.SunDirection)
		return math.Remainder(after-before, 2*math.Pi)
	}
	if byJ, byL := turnedBy(input.KeyJ), turnedBy(input.KeyL); !(byJ < 0) || !(byL > 0) {
		test.Errorf("J turned the sun by %v radians and L by %v; want one back and the other forward", byJ, byL)
	}
}

// A scene.Scene literal is lit by daylight: each light field it leaves zero takes the default
// (Environment.Effective). The viewer's sun control writes SunDirection when the session
// starts, even with no -sun-azimuth or -sun-elevation; the sun's colour and the ambient it left
// zero must still take their defaults, or the scene the program handed the viewer opens dark.
func TestTheViewerKeepsALiteralScenesDaylight(test *testing.T) {
	world := &scene.Scene{}
	session := newViewer(world)
	session.start(DefaultOptions().Start)
	light, defaults := world.Environment.Effective(), scene.DefaultEnvironment()
	if light.SunColor != defaults.SunColor || light.Ambient != defaults.Ambient {
		test.Errorf("a literal scene opened in the viewer has a sun of %v and an ambient of %v; the default light has %v and %v",
			light.SunColor, light.Ambient, defaults.SunColor, defaults.Ambient)
	}
}

// A scene.Scene literal leaves its sun's direction zero, which means the default sun
// (Environment.Effective). The viewer's sun control starts from the sun the scene is lit by, so
// a literal scene opens with the default sun where it was, not one moved to wherever a zero
// direction points.
func TestTheViewerStartsALiteralScenesSunWhereTheDefaultOneIs(test *testing.T) {
	world := &scene.Scene{}
	session := newViewer(world)
	session.start(DefaultOptions().Start)
	got, want := world.Environment.Effective().SunDirection, scene.DefaultEnvironment().SunDirection
	for axis := range 3 {
		if math.Abs(float64(got[axis]-want[axis])) > 1e-5 {
			test.Fatalf("a literal scene opened in the viewer has its sun towards %v; the default sun is towards %v", got, want)
		}
	}
}
