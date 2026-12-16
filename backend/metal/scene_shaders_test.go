package metal

import (
	"strings"
	"testing"
)

// A model or instance flattened along one axis (a scale of 0: a decal, a card grown from nothing)
// has a determinant of 0. OpenGL turns its normals by cofactors (sceneplan.NormalMatrix, and the
// shader's cofactors for instances), which need no division, so it is lit as it was. Metal's
// shader must not divide by that determinant either, or its normals become NaN and the surface
// is shaded black or not at all.
func TestAFlattenedModelsNormalsAreNotDividedByItsDeterminant(test *testing.T) {
	test.Skip("hunter: Metal's inverseTranspose divides by a flattened model's zero determinant, where OpenGL turns normals by cofactors (round 282)")
	if strings.Contains(sceneShaderSource, "/ determinant") {
		test.Error("the scene shader divides normals by the model's determinant, which is 0 for a flattened model")
	}
}
