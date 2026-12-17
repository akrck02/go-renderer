// Package nintendo3ds draws through the Nintendo 3DS's graphics chip, the PICA200, with citro3d. The
// drawing part is built only for the nintendo3ds target (TinyGo); the matrix conversions here are
// plain Go, so they are tested on any computer.
package nintendo3ds

import (
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/sceneplan"
	"github.com/akrck02/go-renderer/viewpoint"
)

// GPUMatrix lays out a matrix the way citro3d and the PICA200 read it: row by row, and inside
// each row the components in reverse order (w, z, y, x). graphics.Matrix is column by column.
func GPUMatrix(matrix graphics.Matrix) [16]float32 {
	var laidOut [16]float32
	for row := range 4 {
		for column := range 4 {
			laidOut[row*4+3-column] = matrix[column*4+row]
		}
	}
	return laidOut
}

// OrthographicTilt is citro3d's Mtx_OrthoTilt for a right-handed view: an orthographic projection
// with the depth range the PICA200 wants, [-1, 0], turned a quarter turn around the view axis,
// because the 3DS's screens are portrait panels mounted on their side.
func OrthographicTilt(left, right, bottom, top, near, far float32) graphics.Matrix {
	var matrix graphics.Matrix
	// Row 0 gives x from y, and row 1 gives y from x: the quarter turn.
	set(&matrix, 0, 1, 2/(top-bottom))
	set(&matrix, 0, 3, (bottom+top)/(bottom-top))
	set(&matrix, 1, 0, 2/(left-right))
	set(&matrix, 1, 3, (left+right)/(right-left))
	set(&matrix, 2, 2, 1/(near-far))
	set(&matrix, 2, 3, 0.5*(near+far)/(near-far)-0.5)
	set(&matrix, 3, 3, 1)
	return matrix
}

// set writes the element at a row and a column of a column-major matrix.
func set(matrix *graphics.Matrix, row, column int, value float32) {
	matrix[column*4+row] = value
}

// openGLToPICA turns OpenGL's clip space into the PICA200's: a quarter turn, because the screens
// are mounted on their side (x from y, y from -x), and depth from [-w, w] to [-w, 0]. sceneplan
// plans frames with OpenGL's matrices, so this goes in front of its view-projection.
var openGLToPICA = graphics.Matrix{
	0, -1, 0, 0, // column 0: x goes to -y
	1, 0, 0, 0, // column 1: y goes to x
	0, 0, 0.5, 0, // column 2: z is halved…
	0, 0, -0.5, 1, // column 3: …and moved down by half of w
}

// GPUViewProjection is an OpenGL view-projection matrix (sceneplan's) made ready for the PICA200.
func GPUViewProjection(openGL graphics.Matrix) graphics.Matrix {
	return openGLToPICA.Multiply(openGL)
}

// Eye is one of the two pictures of the top screen in 3D.
type Eye int

// The two eyes of the top screen in 3D.
const (
	LeftEye Eye = iota
	RightEye
)

// side is -1 for the left eye and 1 for the right one.
func (eye Eye) side() float32 {
	if eye == LeftEye {
		return -1
	}
	return 1
}

// eyeCamera is the camera for one eye: moved sideways by half the separation, looking the same
// way (the two views stay parallel; EyeViewProjection makes them meet at the focal distance).
func eyeCamera(camera viewpoint.Lens, eye Eye, separation float32) viewpoint.Lens {
	right := cameraRight(camera)
	shift := eye.side() * separation / 2
	for axis := range 3 {
		camera.Position[axis] += right[axis] * shift
		camera.Target[axis] += right[axis] * shift
	}
	return camera
}

// EyeViewProjection is an eye's OpenGL view-projection: its camera's, with the picture moved
// sideways so that what lies at the focal distance falls on the same place for both eyes, on the
// plane of the screen; nearer comes out of it, farther goes in.
func EyeViewProjection(camera viewpoint.Lens, eye Eye, separation, focalDistance float32, width, height int) graphics.Matrix {
	matrices := sceneplan.ComputeCameraMatrices(eyeCamera(camera, eye, separation), width, height)
	// A point straight ahead at the focal distance is seen by this eye half the separation to
	// the other side. Moving clip x by this share of w puts it back in the middle, whatever the
	// projection: w is the depth in a perspective one and 1 in an orthographic one.
	focus := matrices.Projection.Apply(graphics.Vector{-eye.side() * separation / 2, 0, -focalDistance, 1})
	shift := -focus[0] / focus[3]
	moveSideways := graphics.Identity()
	moveSideways[12] = shift // x += shift × w: column 3, row 0
	return moveSideways.Multiply(matrices.Projection).Multiply(matrices.View)
}

// cameraRight is the camera's right, of unit length, from the up it looks with (UpDirection): a
// lens with no Up still has one, so the eyes stand apart along it.
func cameraRight(camera viewpoint.Lens) graphics.Vector {
	forward := graphics.Vector{camera.Target[0] - camera.Position[0], camera.Target[1] - camera.Position[1], camera.Target[2] - camera.Position[2], 0}
	return forward.Cross(camera.UpDirection()).Normalize()
}

// depthBiased is a world matrix with a material's DepthBias folded in: the share of the distance
// by which a surface is pulled towards the camera, as the other renderers' vertex shaders pull
// each vertex. A perspective view pulls it towards the camera's position. An orthographic one
// pulls it along the way the camera looks (axis, from sceneplan.DepthBiasAxis, whose w is 1
// then). Both pulls move a point by an affine function of it, so one matrix does either.
func depthBiased(world graphics.Matrix, bias float32, camera, axis graphics.Vector) graphics.Matrix {
	if bias <= 0 {
		return world
	}
	orthographic := axis[3]
	perspective := 1 - orthographic
	cameraAlongAxis := camera[0]*axis[0] + camera[1]*axis[1] + camera[2]*axis[2]
	pull := graphics.Identity()
	for row := range 3 {
		for column := range 3 {
			share := orthographic * axis[row] * axis[column]
			if row == column {
				share += perspective
			}
			pull[column*4+row] -= bias * share
		}
		pull[12+row] = bias * (perspective*camera[row] + orthographic*axis[row]*cameraAlongAxis)
	}
	return pull.Multiply(world)
}
