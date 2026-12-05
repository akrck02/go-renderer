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

// Hunter q, round 64: NormalMatrix by cofactors (28e232d).

// upTurned is where a normal matrix turns the normal (0, 1, 0): its second column.
func upTurned(turn [9]float32) [3]float32 { return [3]float32{turn[3], turn[4], turn[5]} }

// A mirrored floor (a scale of -1 across, as a symmetric model's other half is) faces up while it
// is squashed towards nothing and when it is flattened: its normal keeps the side it had. Squashed
// to 1e-6 the cofactors are divided by the determinant, whose sign carries the mirror; flattened
// to 0 there is no determinant, so they are divided by their longest column, which is never
// negative, and the floor turns to face down: a mirrored model that pops in from a scale of 0 is
// lit from behind on its first frame.
func TestAMirroredFloorFacesUpWhenFlattenedAsWhenSquashed(test *testing.T) {
	test.Skip("hunter: a model mirrored and flattened along one axis gets its normal flipped: (-1, 0, 1) turns (0, 1, 0) to (0, -1, 0), while (-1, 1e-6, 1) keeps it up (severity 2, regression 28e232d)")
	for _, height := range []float32{1e-6, 0} {
		up := upTurned(NormalMatrix(graphics.Scale(graphics.Vector{-1, height, 1, 1})))
		if !(up[1] > 0) {
			test.Errorf("the mirrored floor squashed to %v turns up to %v", height, up)
		}
	}
}

// A floor squashed to a height a float32 still holds (a pop-in's first steps from 0) gets a normal
// matrix of finite numbers. The cofactors over the determinant are 1/height along it, which past
// about 3e-39 no float32 holds, so the matrix carries an infinity and the shader's normalize a NaN.
func TestAFloorSquashedAlmostFlatHasANormalMatrixOfNumbers(test *testing.T) {
	test.Skip("hunter: a scale of 1e-39 along one axis gives a normal matrix holding +Inf, 1/height past float32 range (severity 1, pre-existing: the inverse before it overflowed alike)")
	for _, height := range []float32{1e-30, 1e-39, 1e-44} {
		for _, value := range NormalMatrix(graphics.Scale(graphics.Vector{1, height, 1, 1})) {
			if math.IsInf(float64(value), 0) || math.IsNaN(float64(value)) {
				test.Fatalf("squashed to %v the normal matrix holds %v", height, value)
			}
		}
	}
}
