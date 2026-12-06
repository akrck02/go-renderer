package camera

import (
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/viewpoint"
)

// The names below moved to package viewpoint, so that what plans or draws a frame from a Lens
// needs no input. They stay here for programs written before the move, as the same types and
// values.

// Default projection values, used where a Lens's fields are zero.
//
// Deprecated: use viewpoint.DefaultFieldOfViewRadians, viewpoint.DefaultNear and
// viewpoint.DefaultFar.
const (
	DefaultFieldOfViewRadians = viewpoint.DefaultFieldOfViewRadians
	DefaultNear               = viewpoint.DefaultNear
	DefaultFar                = viewpoint.DefaultFar
)

// Lens is viewpoint.Lens.
//
// Deprecated: use viewpoint.Lens.
type Lens = viewpoint.Lens

// Rig is viewpoint.Rig.
//
// Deprecated: use viewpoint.Rig.
type Rig = viewpoint.Rig

// Ray is viewpoint.Ray.
//
// Deprecated: use viewpoint.Ray.
type Ray = viewpoint.Ray

// Aspect is viewpoint.Aspect.
//
// Deprecated: use viewpoint.Aspect.
func Aspect(width, height int) float64 { return viewpoint.Aspect(width, height) }

// RayThrough is viewpoint.RayThrough.
//
// Deprecated: use viewpoint.RayThrough.
func RayThrough(view Lens, width, height int, x, y float64) (Ray, bool) {
	return viewpoint.RayThrough(view, width, height, x, y)
}

// CoveringLens is viewpoint.CoveringLens.
//
// Deprecated: use viewpoint.CoveringLens.
func CoveringLens(rig Rig, eyes []graphics.Pose, fields []graphics.FieldOfView, near, far float32) (lens Lens, aspect float32) {
	return viewpoint.CoveringLens(rig, eyes, fields, near, far)
}
