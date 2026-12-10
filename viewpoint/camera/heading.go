package camera

import (
	"math"

	"github.com/akrck02/go-renderer/viewpoint"
)

// A heading is a way to face along the ground, in radians clockwise from north, with north
// towards −z and east towards +x: 0 faces (0, −1), π/2 faces (1, 0). Each controller turns in an
// angle of its own (an orbit's Yaw places its camera round the target, so the camera faces the
// other way); this file is the one place that says how each one's angle is a heading, so that
// code switching between controllers, or pointing the sun, asks here instead of working it out.
// The orbit, the walker and the map say theirs here; a headset's RigWalk says its own beside it,
// as the way the head looks depends on the head too.

// HeadingDirection is the direction along the ground, x and z of unit length, a heading faces.
func HeadingDirection(heading float64) (x, z float64) {
	return math.Sin(heading), -math.Cos(heading)
}

// DirectionHeading is the heading that faces a direction along the ground; the direction need
// not be of unit length.
func DirectionHeading(x, z float64) float64 {
	return math.Atan2(x, -z)
}

// LensHeading is the way a lens looks along the ground, whichever controller placed it: from its
// position towards its target, its height left out. A lens looking straight up or down has none,
// and gives 0 (north).
func LensHeading(lens viewpoint.Lens) float64 {
	return DirectionHeading(float64(lens.Target[0]-lens.Position[0]), float64(lens.Target[2]-lens.Position[2]))
}

// Heading is the way the orbit's camera faces along the ground. The camera stands Yaw round its
// target, from +z towards +x, and looks back at it, so it faces −Yaw.
func (orbit *Orbit) Heading() float64 { return wrapAngle(-orbit.Yaw) }

// Face turns the orbit round its target so that its camera faces heading.
func (orbit *Orbit) Face(heading float64) { orbit.Yaw = wrapAngle(-heading) }

// Heading is the way the walker faces along the ground: its Yaw is already a heading.
func (walk *Walk) Heading() float64 { return walk.Yaw }

// Face turns the walker to face heading, keeping how far it looks up or down.
func (walk *Walk) Face(heading float64) { walk.Yaw = wrapAngle(heading) }
