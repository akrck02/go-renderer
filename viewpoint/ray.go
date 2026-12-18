package viewpoint

import (
	"math"

	"github.com/akrck02/go-renderer/graphics"
)

// Ray is a half-line in the scene as it is drawn: from Origin along Direction (of length 1).
// Heights are drawn heights, already multiplied by the scene's vertical exaggeration.
type Ray struct {
	Origin, Direction graphics.Vector
}

// RayThrough returns the ray from the camera through a point of the window: x and y in window
// pixels from the top-left corner of a window width × height pixels (where the pointer is). The
// ray starts on the near plane. It is built from the eye and the way it looks, not from points
// unprojected into the world, so it keeps its direction 10 km from the origin and with a far plane
// any distance away. It is false for a window of no size, a lens that looks nowhere (Target at
// Position, or Up along the line of sight) and a field of view of 0 or less, or π or more.
func RayThrough(view Lens, width, height int, x, y float64) (Ray, bool) {
	forward := view.Direction()
	side := forward.Cross(view.UpDirection()).Normalize()
	if width <= 0 || height <= 0 || side == (graphics.Vector{}) {
		return Ray{}, false
	}
	up := side.Cross(forward)
	fieldOfView, near, _ := view.Projection()
	halfHeight := float32(view.OrthographicHeight / 2) // what the screen's top edge is from its middle
	if !view.IsOrthographic() {
		if !(fieldOfView > 0 && fieldOfView < math.Pi) {
			return Ray{}, false
		}
		halfHeight = float32(math.Tan(float64(fieldOfView) / 2)) // at a distance of 1
	}
	screenX := float32(2*x/float64(width)-1) * halfHeight * float32(Aspect(width, height))
	screenY := float32(1-2*y/float64(height)) * halfHeight
	across := scaled(side, screenX).Add(scaled(up, screenY))
	if view.IsOrthographic() {
		origin := view.Position.Add(across).Add(scaled(forward, near))
		return Ray{Origin: graphics.Vector{origin[0], origin[1], origin[2], 1}, Direction: forward}, true
	}
	direction := forward.Add(across) // a distance of 1 ahead, across to the point
	origin := view.Position.Add(scaled(direction, near))
	return Ray{Origin: graphics.Vector{origin[0], origin[1], origin[2], 1}, Direction: direction.Normalize()}, true
}

// scaled is a direction made longer by a factor (w is left as it is).
func scaled(direction graphics.Vector, factor float32) graphics.Vector {
	return graphics.Vector{direction[0] * factor, direction[1] * factor, direction[2] * factor, direction[3]}
}

// At returns the point at a distance along the ray.
func (ray Ray) At(distance float32) graphics.Vector {
	return graphics.Vector{
		ray.Origin[0] + ray.Direction[0]*distance,
		ray.Origin[1] + ray.Direction[1]*distance,
		ray.Origin[2] + ray.Direction[2]*distance,
		1,
	}
}

// PointAtHeight returns where the ray meets the horizontal plane at a drawn height: a flat floor,
// a table top. It is false when the ray runs parallel to the plane or away from it.
func (ray Ray) PointAtHeight(height float32) (graphics.Vector, bool) {
	if math.Abs(float64(ray.Direction[1])) < 1e-9 {
		return graphics.Vector{}, false
	}
	distance := (height - ray.Origin[1]) / ray.Direction[1]
	if distance < 0 {
		return graphics.Vector{}, false
	}
	return ray.At(distance), true
}

// groundSamples is how many points the search for the ground looks at along the ray before it
// narrows down a crossing: enough not to step over a hill in a scene's relief.
const groundSamples = 512

// groundMargin is how far, as a share of the relief's size (at least 1 scene unit), the search
// for the ground reaches past the lowest and highest heights. Without it a ground lying at the
// lowest height (a flat plain, the common floor of a scene) sat exactly at the search's last
// point, and rounding put that point a hair above it as often as not: a click on it missed.
const groundMargin = 1e-3

// PointOnGround returns the first point where the ray meets a relief: ground gives the height of
// the ground at a point (in true heights, as scene.Scene.GroundHeight does, false where there is
// none), verticalScale is the exaggeration it is drawn with, and lowest and highest bound the
// ground's true heights (the scene's bounds), so the search only covers where it can be. The
// point returned has the true height. It is false when the ray misses the ground.
func (ray Ray) PointOnGround(ground func(x, z float32) (float32, bool), verticalScale, lowest, highest float32) (graphics.Vector, bool) {
	if verticalScale <= 0 {
		verticalScale = 1
	}
	margin := groundMargin * max(1, highest-lowest, abs32(lowest), abs32(highest)) * verticalScale
	start, end, crosses := ray.slab(lowest*verticalScale-margin, highest*verticalScale+margin)
	if !crosses {
		return graphics.Vector{}, false
	}
	// where there is no ground, the ray counts as above it: else the search, and refine's narrowing,
	// would take the missing ground for ground at height 0
	above := func(distance float32) bool {
		point := ray.At(distance)
		height, found := ground(point[0], point[2])
		return !found || point[1] > height*verticalScale
	}
	previous, wasAbove := start, above(start)
	for sample := 1; sample <= groundSamples; sample++ {
		distance := start + (end-start)*float32(sample)/groundSamples
		isAbove := above(distance)
		if wasAbove && !isAbove {
			return ray.refine(above, previous, distance, verticalScale), true
		}
		previous, wasAbove = distance, isAbove
	}
	return graphics.Vector{}, false
}

// slab returns the part of the ray between two drawn heights.
func (ray Ray) slab(lowest, highest float32) (start, end float32, crosses bool) {
	if math.Abs(float64(ray.Direction[1])) < 1e-9 {
		inside := ray.Origin[1] >= lowest && ray.Origin[1] <= highest
		return 0, 0, inside
	}
	first := (highest - ray.Origin[1]) / ray.Direction[1]
	second := (lowest - ray.Origin[1]) / ray.Direction[1]
	start, end = max(min(first, second), 0), max(first, second)
	return start, end, end > start
}

// refine narrows the crossing between a distance above the ground and one below it.
func (ray Ray) refine(above func(float32) bool, over, under, verticalScale float32) graphics.Vector {
	for range 40 {
		middle := (over + under) / 2
		if above(middle) {
			over = middle
		} else {
			under = middle
		}
	}
	point := ray.At(under)
	point[1] /= verticalScale
	return point
}
