package camera

import "math"

// finiteStick is a stick's lean as the cameras take it: at rest when either axis is not a number
// or is infinite. A pad's driver may read such a value for a frame, and a camera moved by it is at
// NaN from then on, as clamping keeps NaN (math.Min and math.Max return it).
func finiteStick(x, y float64) (float64, float64) {
	if !isFinite(x) || !isFinite(y) {
		return 0, 0
	}
	return x, y
}

// finitePointer is a pointer's movement, or a wheel's, as the cameras take it: none when either
// part is not a number or is infinite, as finiteStick does for a stick. A window system may give a
// cursor such a place for a frame (a window of no size, a driver's glitch).
func finitePointer(deltaX, deltaY float64) (float64, float64) { return finiteStick(deltaX, deltaY) }

// finiteScroll is a wheel's turn as the cameras take it: none when it is not a number or infinite.
func finiteScroll(steps float64) float64 {
	if !isFinite(steps) {
		return 0
	}
	return steps
}

func isFinite(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }

// isFiniteOnGround tells whether a target's place on the ground is a number: a drag so long it
// sends the target past float32's range (to infinity) is not taken.
func isFiniteOnGround(x, z float32) bool { return isFinite(float64(x)) && isFinite(float64(z)) }

// wrapAngle brings an angle in radians into -π…π. A yaw that grew huge (a cursor read at 1e300
// for a frame) stays a number, but one so large that a turn of a few hundredths no longer changes
// it: the camera would not turn again. Wrapped, it turns as before after that frame.
func wrapAngle(radians float64) float64 { return math.Remainder(radians, 2*math.Pi) }
