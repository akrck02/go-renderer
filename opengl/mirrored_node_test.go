package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
)

// A node mirrored by a negative scale (a model's left half made from its right, as exporters
// write symmetric models) turns its triangles round: glTF says their front is then the side whose
// corners go clockwise. The vertex shader keeps the normals on their side (cofactors), but the
// fragment shader turns a normal round on every triangle seen from its back (gl_FrontFacing), and
// a mirrored triangle's front is now its back to OpenGL: lit from the other side, the sunlit
// floor comes out dark. A floor mirrored left for right is the same floor and must look the same.
func TestAFloorMirroredLeftForRightIsLitAsItWas(test *testing.T) {
	test.Skip("hunter: the fragment shader turns the normal of every triangle seen from its back, and a mirrored node's front faces are its back to OpenGL, so a mirrored mesh is lit inside out (severity 2, pre-existing)")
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
	floor.Transform = graphics.Scale(graphics.Vector{-1, 1, 1, 1})
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	if got := middlePixel(); got != want {
		test.Errorf("the mirrored floor shows %v where the floor showed %v", got, want)
	}
}
