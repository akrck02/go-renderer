package camera

import "math"

// finiteStick is a stick's lean as the cameras take it: at rest when either axis is not a number
// or is infinite. A pad's driver may read such a value for a frame, and a camera moved by it is at
// NaN from then on, as clamping keeps NaN (math.Min and math.Max return it).
func finiteStick(x, y float64) (float64, float64) {
	if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
		return 0, 0
	}
	return x, y
}
