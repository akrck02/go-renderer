package sceneplan

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// inverseTranspose is the normal matrix as it was worked out before cofactors: the transpose of
// the model's inverse, column by column.
func inverseTranspose(model graphics.Matrix) [9]float32 {
	inverse, _ := model.Inverse()
	return [9]float32{inverse[0], inverse[4], inverse[8], inverse[1], inverse[5], inverse[9], inverse[2], inverse[6], inverse[10]}
}

// A model with an inverse, mirrored or not, turns normals as its inverse transpose does: the
// cofactors change only models flattened along an axis.
func TestAModelWithAnInverseTurnsNormalsByItsInverseTranspose(test *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	scale := func() float32 { return (0.2 + 3*random.Float32()) * float32([]int{-1, 1}[random.IntN(2)]) }
	for range 200 {
		model := graphics.RotateY(random.Float64() * 6).Multiply(graphics.RotateX(random.Float64() * 6)).
			Multiply(graphics.Scale(graphics.Vector{scale(), scale(), scale(), 1}))
		got, want := NormalMatrix(model), inverseTranspose(model)
		for index := range got {
			if math.Abs(float64(got[index]-want[index])) > 1e-4*max(1, math.Abs(float64(want[index]))) {
				test.Fatalf("model %v: normal matrix %v; want %v", model, got, want)
			}
		}
	}
}

// A model flattened along two axes, or not finite, keeps its normals as they are.
func TestAModelFlattenedTwiceOrNotFiniteKeepsItsNormals(test *testing.T) {
	identity := [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}
	nan := float32(math.NaN())
	for _, model := range []graphics.Matrix{
		graphics.Scale(graphics.Vector{1, 0, 0, 1}),
		graphics.Scale(graphics.Vector{nan, 1, 1, 1}),
	} {
		if got := NormalMatrix(model); got != identity {
			test.Errorf("model %v: normal matrix %v; want the identity", model, got)
		}
	}
}

// Working out a normal matrix allocates nothing: it runs for every draw.
func TestANormalMatrixAllocatesNothing(test *testing.T) {
	model := graphics.Scale(graphics.Vector{1, 0, 1, 1})
	if allocations := testing.AllocsPerRun(100, func() { _ = NormalMatrix(model) }); allocations != 0 {
		test.Fatalf("a normal matrix allocated %v times", allocations)
	}
}

// upTurned is where a normal matrix turns the normal (0, 1, 0): its second column.
func upTurned(turn [9]float32) [3]float32 { return [3]float32{turn[3], turn[4], turn[5]} }

// A floor flattened along its height (a pop-in from a scale of 0, a sign on a wall), squashed
// towards it, mirrored or turned, still faces the way its up was turned. A model with no inverse
// that fell back to the identity kept the normals as before a tilt, so a sheet on a wall was lit as
// if it lay on the ground. A mirrored one squashed to 1e-6 has its cofactors divided by the
// determinant, whose sign carries the mirror; flattened to 0 there is no determinant, and divided
// by their longest column, which is never negative, it faced down: lit from behind on its first
// frame. Its side is read from how its two other axes turn about the flattened one, which a turn
// about it keeps.
func TestAFlattenedFloorFacesTheWayItsUpWasTurned(test *testing.T) {
	up := graphics.Vector{0, 1, 0, 0}
	tilt := graphics.RotateX(math.Pi / 2) // the floor's up turns to face along z
	cases := []struct {
		name   string
		model  graphics.Matrix
		facing graphics.Vector
	}{
		{"tilted on its side", tilt.Multiply(graphics.Scale(graphics.Vector{1, 0, 1, 1})), tilt.Apply(up)},
		{"mirrored, squashed", graphics.Scale(graphics.Vector{-1, 1e-6, 1, 1}), up},
		{"mirrored", graphics.Scale(graphics.Vector{-1, 0, 1, 1}), up},
		{"mirrored, turned about its up", graphics.RotateY(2 * math.Pi / 3).Multiply(graphics.Scale(graphics.Vector{-1, 0, 1, 1})), up},
	}
	for _, each := range cases {
		turned := upTurned(NormalMatrix(each.model))
		length := math.Sqrt(float64(turned[0]*turned[0] + turned[1]*turned[1] + turned[2]*turned[2]))
		along := float64(turned[0]*each.facing[0]+turned[1]*each.facing[1]+turned[2]*each.facing[2]) / length
		if !(along > 0.99) {
			test.Errorf("the floor %s turns up to %v; want along %v", each.name, turned, each.facing)
		}
	}
}

// A floor squashed to a height a float32 still holds (a pop-in's first steps from 0) gets a normal
// matrix of finite numbers. The cofactors over the determinant are 1/height along it, which past
// about 3e-39 no float32 holds, so the matrix carries an infinity and the shader's normalize a NaN.
func TestAFloorSquashedAlmostFlatHasANormalMatrixOfNumbers(test *testing.T) {
	for _, height := range []float32{1e-30, 1e-39, 1e-44} {
		for _, value := range NormalMatrix(graphics.Scale(graphics.Vector{1, height, 1, 1})) {
			if math.IsInf(float64(value), 0) || math.IsNaN(float64(value)) {
				test.Fatalf("squashed to %v the normal matrix holds %v", height, value)
			}
		}
	}
}

// The shaders turn a normal round on a face seen from behind for its model's handedness, and
// NormalMatrix keeps the normals' side by the same reading: the two must agree for a mirror
// flattened to nothing along an axis, whose determinant is 0, as they do for a plain mirror.
func TestHandednessReadsAFlattenedMirrorAsNormalMatrixDoes(test *testing.T) {
	for name, want := range map[graphics.Vector]float32{
		{1, 1, 1, 1}: 1, {-1, 1, 1, 1}: -1, {1, 0, 1, 1}: 1, {-1, 0, 1, 1}: -1,
	} {
		if got := Handedness(graphics.Scale(name)); got != want {
			test.Errorf("a scale of %v has handedness %v, want %v", name, got, want)
		}
	}
}
