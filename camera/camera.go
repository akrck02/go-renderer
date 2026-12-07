// Package camera is the controllers that move where a scene is seen from: an orbit, a walker, a
// map, and a headset's rig walked with a pad's sticks.
//
// Controllers are independent of the graphics backend: they read an input.State and write a
// viewpoint.Lens (or move a viewpoint.Rig). A GroundFunc lets them follow a terrain without
// knowing about it. The Lens itself, and the maths of rays and rigs, are in package viewpoint,
// so what only draws from a Lens needs no input. Each controller turns in an angle of its own;
// heading.go says which way each one faces, in the one rule the sun and the map use too.
package camera

import (
	"cmp"

	"github.com/akrck02/go-renderer/graphics"
)

// GroundFunc returns the ground height at (x, z) in world units, and false when there is no ground there.
type GroundFunc func(x, z float32) (float32, bool)

// targetOnGround is where a controller looks at: the target kept inside its limits (minimum x,
// maximum x, minimum z, maximum z; all zero for none) and set on the ground under it, its height
// scaled and never below zero.
func targetOnGround(target graphics.Vector, limits [4]float32, ground GroundFunc, verticalScale float32) graphics.Vector {
	if limits != [4]float32{} {
		target[0] = max(limits[0], min(limits[1], target[0]))
		target[2] = max(limits[2], min(limits[3], target[2]))
	}
	if height, found := ground.scaledHeight(target[0], target[2], verticalScale); found {
		target[1] = max(0, height)
	}
	return target
}

// scaledHeight is the ground's height at (x, z) stretched by the vertical scale (0 = 1), as the
// ground is drawn; false where there is no ground, or no ground function at all.
func (ground GroundFunc) scaledHeight(x, z, verticalScale float32) (float32, bool) {
	if ground == nil {
		return 0, false
	}
	height, found := ground(x, z)
	return height * cmp.Or(verticalScale, 1), found
}

// arrowTurnRadiansPerSecond is how fast the left and right arrows turn the orbit and the walker.
const arrowTurnRadiansPerSecond = 1.6

// clamp keeps value between minimum and maximum.
func clamp(value, minimum, maximum float64) float64 {
	return max(minimum, min(maximum, value))
}
