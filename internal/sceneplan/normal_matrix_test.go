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
