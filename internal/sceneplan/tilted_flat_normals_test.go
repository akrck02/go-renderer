package sceneplan

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// Hunter q, round 61: the normal matrix of a model flattened along one axis (561a5da).

// A floor tilted on its side and flattened along its own height (a pop-in from a scale of 0, a
// sign on a wall) still faces the way it was tilted: its normals turn by the rotation. A model
// with no inverse falls back to the identity, which keeps the normals as they were before the
// tilt, so the sheet on the wall is lit as if it lay on the ground. Cofactors, which the opengl
// shader now uses for instances, turn it right. gles, the 3DS, opengl nodes and the merged
// instances all use NormalMatrix.
func TestAFlattenedTiltedFloorFacesTheWayItWasTilted(test *testing.T) {
	test.Skip("hunter: NormalMatrix falls back to the identity for a model with no inverse, so a tilted model flattened along its height keeps its normals pointing up (severity 2, pre-existing, now on opengl nodes too since 561a5da)")
	tilt := graphics.RotateX(math.Pi / 2) // the floor's up turns to face along z
	flattened := tilt.Multiply(graphics.Scale(graphics.Vector{1, 0, 1, 1}))
	tilted := tilt.Apply(graphics.Vector{0, 1, 0, 0})
	turn := NormalMatrix(flattened)
	up := [3]float32{turn[3], turn[4], turn[5]} // the second column: where (0, 1, 0) goes
	length := math.Sqrt(float64(up[0]*up[0] + up[1]*up[1] + up[2]*up[2]))
	facing := float64(up[0]*tilted[0]+up[1]*tilted[1]+up[2]*tilted[2]) / length
	if !(facing > 0.99) {
		test.Errorf("the flattened floor's normal is %v; want along %v", up, tilted)
	}
}

// The same tilted floor, not flattened, faces the way it was tilted: the lock-in for the usual case.
func TestATiltedFloorFacesTheWayItWasTilted(test *testing.T) {
	tilt := graphics.RotateX(math.Pi / 2)
	tilted := tilt.Apply(graphics.Vector{0, 1, 0, 0})
	turn := NormalMatrix(tilt.Multiply(graphics.Scale(graphics.Vector{1, 0.5, 1, 1})))
	up := [3]float32{turn[3], turn[4], turn[5]}
	length := math.Sqrt(float64(up[0]*up[0] + up[1]*up[1] + up[2]*up[2]))
	if facing := float64(up[0]*tilted[0]+up[1]*tilted[1]+up[2]*tilted[2]) / length; !(facing > 0.99) {
		test.Errorf("the tilted floor's normal is %v; want along %v", up, tilted)
	}
}
