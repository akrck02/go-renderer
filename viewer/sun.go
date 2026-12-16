package viewer

import (
	"math"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint/camera"
)

// The sun's limits and speed, in radians.
const (
	highestSunElevation = 1.5
	lowestSunElevation  = -1.2
	nightSunElevation   = -0.45 // well below the horizon, but the moon and stars still above
	lowestDayElevation  = 0.3   // where N brings the sun back to when the scene starts at night
	sunRadiansPerSecond = 0.8
	radiansPerDegree    = math.Pi / 180
)

// sunControl moves the scene's sun with the keys and the options. It keeps the angles apart from
// the direction so that turning the sun does not drift, and the day's elevation so that N can go
// back to it after the night.
type sunControl struct {
	azimuth      float64 // radians: a heading, as camera.HeadingDirection reads it
	elevation    float64 // radians above the horizon
	dayElevation float64 // elevation to return to when leaving the night
}

// newSunControl starts from the sun the scene is lit by: a direction left zero is the default
// sun's (Environment.Effective).
func newSunControl(environment *scene.Environment) sunControl {
	azimuth, elevation := sunAnglesFromDirection(environment.Effective().SunDirection)
	return sunControl{azimuth: azimuth, elevation: elevation, dayElevation: math.Max(elevation, lowestDayElevation)}
}

// steer moves the sun with J and L (around) and I and K (up and down). Otherwise it follows the
// scene's sun, which the program's update may be changing.
func (control *sunControl) steer(environment *scene.Environment, state *input.State, seconds float64) {
	if !anyDown(state, input.KeyJ, input.KeyL, input.KeyI, input.KeyK) {
		control.azimuth, control.elevation = sunAnglesFromDirection(environment.Effective().SunDirection)
		return
	}
	step := sunRadiansPerSecond * seconds
	control.azimuth += state.KeyAxis(input.KeyJ, input.KeyL) * step
	if raise := state.KeyAxis(input.KeyK, input.KeyI); raise != 0 {
		control.elevation = math.Max(lowestSunElevation, math.Min(highestSunElevation, control.elevation+raise*step))
	}
	control.shine(environment)
}

// place sets the sun from angles in degrees; NaN keeps the current angle.
func (control *sunControl) place(environment *scene.Environment, azimuthDegrees, elevationDegrees float64) {
	if !math.IsNaN(azimuthDegrees) {
		control.azimuth = azimuthDegrees * radiansPerDegree
	}
	if !math.IsNaN(elevationDegrees) {
		control.elevation = elevationDegrees * radiansPerDegree
	}
	control.shine(environment)
}

// toggleNight puts the sun well below the horizon, or back where it was during the day.
func (control *sunControl) toggleNight(environment *scene.Environment) {
	if control.elevation > 0 {
		control.dayElevation = control.elevation
		control.elevation = nightSunElevation
	} else {
		control.elevation = control.dayElevation
	}
	control.shine(environment)
}

// shine points the scene's sun along the angles.
func (control *sunControl) shine(environment *scene.Environment) {
	environment.SunDirection = sunDirectionFromAngles(control.azimuth, control.elevation)
}

func anyDown(state *input.State, keys ...input.Key) bool {
	for _, key := range keys {
		if state.Down(key) {
			return true
		}
	}
	return false
}

// sunDirectionFromAngles converts an azimuth, a heading in camera's sense, and an elevation to a
// direction towards the sun.
func sunDirectionFromAngles(azimuth, elevation float64) graphics.Vector {
	towardsX, towardsZ := camera.HeadingDirection(azimuth)
	return graphics.Vector{
		float32(towardsX * math.Cos(elevation)),
		float32(math.Sin(elevation)),
		float32(towardsZ * math.Cos(elevation)),
		0,
	}
}

func sunAnglesFromDirection(direction graphics.Vector) (azimuth, elevation float64) {
	unit := direction.Normalize()
	return camera.DirectionHeading(float64(unit[0]), float64(unit[2])), math.Asin(float64(unit[1]))
}
