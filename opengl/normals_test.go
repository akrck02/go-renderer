package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// An instance flattened along its height is lit as the plain instance: instances turn their
// normals by cofactors, which need no inverse, rather than by the inverse a flattened instance
// has not got.
func TestAFlattenedInstanceIsLitAsThePlainOne(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	renderer, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.Shadows.Enabled = false
	world, lens := nightGround()
	world.Environment.SunDirection = graphics.Vector{0.3, 1, 0.2, 0}.Normalize()
	world.Environment.Ambient = 0.3
	floor := world.Nodes[0]
	floor.Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	want := middlePixel()
	floor.Instances.Transforms[0] = graphics.Scale(graphics.Vector{1, 0, 1, 1})
	floor.Instances.Dirty = true
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	if got := middlePixel(); got != want {
		test.Errorf("the flattened instance shows %v where the plain one showed %v", got, want)
	}
}
