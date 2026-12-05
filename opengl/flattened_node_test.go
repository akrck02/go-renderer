package opengl

import (
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
)

// Hunter q, round 55: the scene's math with scales of zero.

// middlePixel is the pixel at the middle of a lightTestSide square frame.
func middlePixel() [4]byte {
	var pixel [4]byte
	gl.ReadPixels(lightTestSide/2, lightTestSide/2, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(&pixel[0]))
	return pixel
}

// A floor flattened along its own height (a scale of 0 in y, which changes nothing of a flat
// floor) is lit as it was: the vertex shader turns normals by transpose(inverse(mat3(model))), and
// the inverse of a matrix that squashes an axis to nothing does not exist, so the GPU gets
// infinities and NaN for the normal. gles, which inverts on the processor, falls back to the
// identity (sceneplan.NormalMatrix).
func TestAFloorFlattenedAlongItsHeightIsLitAsItWas(test *testing.T) {
	test.Skip("hunter: a node scaled 0 along one axis gets a NaN normal from the shader's inverse(mat3(model)) in opengl (severity 2, pre-existing)")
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
	floor.Transform = graphics.Identity()
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	want := middlePixel()
	floor.Transform = graphics.Scale(graphics.Vector{1, 0, 1, 1})
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	if got := middlePixel(); got != want {
		test.Errorf("the flattened floor shows %v where the floor showed %v", got, want)
	}
}
