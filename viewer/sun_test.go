package viewer

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

const angleTolerance = 1e-5

// N twice must give back the day the user had, not a fixed one.
func TestNightAndBackReturnsTheSunToItsDayElevation(t *testing.T) {
	environment := scene.Environment{}
	control := newSunControl(&environment)
	control.place(&environment, 90, 40)

	control.toggleNight(&environment)
	if _, elevation := sunAnglesFromDirection(environment.SunDirection); elevation >= 0 {
		t.Fatalf("at night the sun is at %v radians, want below the horizon", elevation)
	}
	control.toggleNight(&environment)
	_, elevation := sunAnglesFromDirection(environment.SunDirection)
	if math.Abs(elevation-40*radiansPerDegree) > angleTolerance {
		t.Errorf("back to day the sun is at %v radians, want %v", elevation, 40*radiansPerDegree)
	}
}

// The -sun-azimuth and -sun-elevation options may be given alone: the other angle stays.
func TestPlacingTheSunWithOneAngleKeepsTheOther(t *testing.T) {
	environment := scene.Environment{}
	control := newSunControl(&environment)
	control.place(&environment, 90, 30)

	control.place(&environment, math.NaN(), 60)
	azimuth, elevation := sunAnglesFromDirection(environment.SunDirection)
	if math.Abs(azimuth-90*radiansPerDegree) > angleTolerance || math.Abs(elevation-60*radiansPerDegree) > angleTolerance {
		t.Errorf("the sun is at azimuth %v, elevation %v radians; want %v, %v",
			azimuth, elevation, 90*radiansPerDegree, 60*radiansPerDegree)
	}
}
