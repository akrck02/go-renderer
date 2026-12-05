// Package camera is where a scene is seen from (a Lens) and the controllers that move it.
//
// Controllers are independent of the graphics backend: they read an input.State and
// write a Lens. A GroundFunc lets them follow a terrain without knowing about it.
package camera

import (
	"cmp"
	"math"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/input"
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
	// FieldOfViewRadians is the vertical field of view; 0 is DefaultFieldOfViewRadians.
	FieldOfViewRadians float32
	// Near and Far are the distances of the clipping planes; 0 is DefaultNear and DefaultFar.
	Near float32
	Far  float32
	// OrthographicHeight, when above 0, makes the camera orthographic: no perspective, and this
	// many world units fit between the bottom and the top of the screen. Maps and isometric views
	// use it; 0 keeps the perspective of FieldOfViewRadians.
	OrthographicHeight float32
}

// IsOrthographic tells whether the camera has no perspective.
func (camera Lens) IsOrthographic() bool { return camera.OrthographicHeight > 0 }

// ProjectionMatrix returns the camera's projection for OpenGL, perspective or orthographic, for a
// screen of this width over height.
func (camera Lens) ProjectionMatrix(aspect float64) graphics.Matrix {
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

// Aspect returns a frame's width over its height, or 1 for a frame of no size (a minimized
// window): nothing is drawn into it, but the projection stays made of numbers a GPU can take.
func Aspect(width, height int) float64 {
	if width <= 0 || height <= 0 {
		return 1
	}
	return float64(width) / float64(height)
}

// GroundFunc returns the ground height at (x, z) in world units, and false when there is no ground there.
type GroundFunc func(x, z float32) (float32, bool)

// Controller moves a camera from input.
type Controller interface {
	Update(state *input.State, seconds float64, camera *Lens)
}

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

// keyAxis reads two opposite keys as one axis: -1 while the first is held, 1 while the second is,
// 0 while neither or both are.
func keyAxis(state *input.State, negative, positive input.Key) float64 {
	axis := 0.0
	if state.Down(negative) {
		axis--
	}
	if state.Down(positive) {
		axis++
	}
	return axis
}

func clamp(value, minimum, maximum float64) float64 {
	return math.Max(minimum, math.Min(maximum, value))
}
