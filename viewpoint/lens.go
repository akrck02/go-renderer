// Package viewpoint is where a scene is seen from. It holds a Lens (an eye, where it looks, and
// how the view is projected) and the ray through a point of the window. It also holds a headset's
// Rig, with the one lens that covers both eyes. It is maths alone: what moves a viewpoint from input is in package
// camera, so what plans or draws a frame from a Lens takes in no input.
package viewpoint

import (
	"cmp"
	"math"

	"github.com/akrck02/go-renderer/graphics"
)

// Default projection values, used where a Lens's fields are zero.
const (
	DefaultFieldOfViewRadians = math.Pi / 4
	DefaultNear               = 0.1
	DefaultFar                = 1000
)

// Lens is where a scene is seen from: a position looking at a target, with up saying which way
// is up, and how the view is projected onto the screen.
type Lens struct {
	Position graphics.Vector
	Target   graphics.Vector
	Up       graphics.Vector // zero is +y (UpDirection)
	// FieldOfViewRadians is the vertical field of view; 0 is DefaultFieldOfViewRadians. It must
	// be less than π: a view of half a turn or more has no picture plane, and RayThrough gives no
	// ray through it.
	FieldOfViewRadians float32
	// Near and Far are the distances of the clipping planes; 0 is DefaultNear and DefaultFar.
	// Near must be above 0 and less than Far: with Near past Far, depth runs backwards and what
	// is far is drawn over what is near.
	Near float32
	Far  float32
	// OrthographicHeight, when above 0, makes the camera orthographic: no perspective, and this
	// many world units fit between the bottom and the top of the screen. Maps and isometric views
	// use it; 0 keeps the perspective of FieldOfViewRadians.
	OrthographicHeight float32
	// Focus is how far ahead the lens looks at what it shows, which what is sized to the view goes
	// by (a frame's shadowed region, and where it is centred); 0, or below 0, is the distance to
	// Target, the place an orbit or a map looks at. Facing sets it to 1, as its Target is no place
	// but a direction's far point.
	Focus float32
}

// IsOrthographic tells whether the camera has no perspective.
func (camera Lens) IsOrthographic() bool { return camera.OrthographicHeight > 0 }

// ProjectionMatrix returns the camera's projection for OpenGL, perspective or orthographic, for a
// screen of this width over height. An aspect that is not above 0 (a frame of no size) is taken
// as 1, as Aspect gives, so the projection stays made of numbers.
func (camera Lens) ProjectionMatrix(aspect float64) graphics.Matrix {
	if !(aspect > 0) {
		aspect = 1
	}
	fieldOfView, near, far := camera.Projection()
	if !camera.IsOrthographic() {
		return graphics.PerspectiveOpenGL(float64(fieldOfView), aspect, float64(near), float64(far))
	}
	halfHeight := camera.OrthographicHeight / 2
	halfWidth := halfHeight * float32(aspect)
	return graphics.OrthographicOpenGL(-halfWidth, halfWidth, -halfHeight, halfHeight, near, far)
}

// Projection returns the camera's field of view (radians) and clipping planes, with the defaults
// where its fields are zero.
func (camera Lens) Projection() (fieldOfViewRadians, near, far float32) {
	return cmp.Or(camera.FieldOfViewRadians, DefaultFieldOfViewRadians), cmp.Or(camera.Near, DefaultNear), cmp.Or(camera.Far, DefaultFar)
}

// UpDirection returns which way is up for the camera: Up, or where Up is zero, +y, the way a
// scene's ground lies flat along x and z. A camera looking straight down or up, along +y itself,
// takes -z instead, so a map seen from above has its far side at the top. Up along the line of
// sight would make a view matrix of nothing.
func (camera Lens) UpDirection() graphics.Vector {
	if camera.Up != (graphics.Vector{}) {
		return camera.Up
	}
	if camera.Target[0] == camera.Position[0] && camera.Target[2] == camera.Position[2] {
		return graphics.Vector{0, 0, -1, 0}
	}
	return graphics.Vector{0, 1, 0, 0}
}

// ViewMatrix returns the matrix from the world to the camera's eye, with +y up where Up is zero.
func (camera Lens) ViewMatrix() graphics.Matrix {
	return graphics.LookAt(camera.Position, camera.Target, camera.UpDirection())
}

// Facing returns the lens looking from its Position along direction (a unit vector). Its Target
// is placed as far ahead as the lens stands from the origin (aimedTarget): a target one unit ahead
// is rounded in float32 by millimetres 50 km out, which turns the view by thousandths of a radian.
// That Target is no place, so Facing sets Focus to 1, the distance a unit target had: set Focus
// after it for another, as an orthographic lens standing high must, or what it shows is taken to
// lie a unit in front of it. Aim a view with Facing rather than setting Target to Position plus a
// direction.
func (camera Lens) Facing(direction graphics.Vector) Lens {
	camera.Target = aimedTarget(camera.Position, direction)
	camera.Focus = 1
	return camera
}

// FocusDistance is how far ahead the lens looks at what it shows: Focus, or the distance to
// Target when Focus is 0 or below.
func (camera Lens) FocusDistance() float32 {
	if camera.Focus > 0 {
		return camera.Focus
	}
	toward := camera.Target.Add(camera.negatedPosition())
	return float32(math.Sqrt(float64(toward.Dot(toward))))
}

// Direction is the unit vector the lens looks along, from Position toward Target; zero when the
// two are the same point.
func (camera Lens) Direction() graphics.Vector {
	return camera.Target.Add(camera.negatedPosition()).Normalize()
}

// negatedPosition is the lens's Position as a direction pointing back to the origin.
func (camera Lens) negatedPosition() graphics.Vector {
	return graphics.Vector{-camera.Position[0], -camera.Position[1], -camera.Position[2], -camera.Position[3]}
}

// aimedTarget is the target of a view built from two float32 points: the point ahead of from
// along direction (a unit vector) by as far as from lies from the origin, plus a unit. float32
// rounds a coordinate by about 6e-8 of its size, so a point that much further ahead keeps the
// direction to about 2e-7, wherever the view stands, well inside a covering lens's margin.
func aimedTarget(from, direction graphics.Vector) graphics.Vector {
	ahead := float32(math.Sqrt(float64(from[0]*from[0]+from[1]*from[1]+from[2]*from[2]))) + 1
	target := from
	for axis := range 3 {
		target[axis] += direction[axis] * ahead
	}
	return target
}

// UsableSeconds returns a frame's time if a camera can step by it, finite and at least 0, and 0
// otherwise: a time worked out from 0/0, an overflow or a clock that went back is taken for a frame
// that took no time, rather than left to turn a camera's place and aim into NaN for good.
func UsableSeconds(seconds float64) float64 {
	if !(seconds >= 0) || math.IsInf(seconds, 1) { // NaN compares false, so it is refused too
		return 0
	}
	return seconds
}

// Aspect returns a frame's width over its height, or 1 for a frame of no size (a minimized
// window): nothing is drawn into it, but the projection stays made of numbers a GPU can take.
func Aspect(width, height int) float64 {
	if width <= 0 || height <= 0 {
		return 1
	}
	return float64(width) / float64(height)
}
