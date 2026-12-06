package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// An instance mirrored by a negative scale turns its triangles round as a mirrored node does
// (TestAFloorMirroredLeftForRightIsLitAsItWas): drawn instanced, it must be lit as it was too.
func TestAFloorInstanceMirroredLeftForRightIsLitAsItWas(test *testing.T) {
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
	floor.Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	want := middlePixel()
	floor.Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Scale(graphics.Vector{-1, 1, 1, 1})}}
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	if got := middlePixel(); got != want {
		test.Errorf("the mirrored floor instance shows %v where the floor showed %v", got, want)
	}
}
