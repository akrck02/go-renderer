package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// A floor flattened along its height (a scale of 0 in y, which changes nothing of a flat floor)
// and mirrored left for right is still the same floor, its triangles wound the other way. Its
// determinant is 0, so its handedness cannot be read from the determinant's sign: the processor
// (sceneplan's handedness) reads it from the cofactors and keeps the normals up, and the shader
// must agree, as a node and as an instance. (The instance is lit right today only because two
// mistakes cancel: the shader's cofactors turn its normal down, and the zero determinant turns it
// up again.)
func TestAFlattenedMirroredFloorIsLitAsItWas(test *testing.T) {
	test.Skip("hunter: a node scaled (-1, 0, 1) is lit from below; the shaders take a zero determinant as not mirrored while NormalMatrix reads its handedness from the cofactors, a case 67ab8f9 leaves out (severity 2, pre-existing)")
	openTestContext(test, lightTestSide, lightTestSide)
	renderer, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.Shadows.Enabled = false
	world, lens := nightGround()
	world.Environment.SunDirection = graphics.Vector{0.3, 1, 0.2, 0}.Normalize()
	floor := world.Nodes[0]
	floor.Transform = graphics.Identity()
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	want := middlePixel()
	flattenedMirror := graphics.Scale(graphics.Vector{-1, 0, 1, 1})
	floor.Transform = flattenedMirror
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	if got := middlePixel(); got != want {
		test.Errorf("the flattened mirrored floor shows %v where the floor showed %v", got, want)
	}
	floor.Transform = graphics.Identity()
	floor.Instances = &scene.Instances{Transforms: []graphics.Matrix{flattenedMirror}}
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	if got := middlePixel(); got != want {
		test.Errorf("the flattened mirrored floor instance shows %v where the floor showed %v", got, want)
	}
}
