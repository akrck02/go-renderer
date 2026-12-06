package opengl

import (
	"slices"
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 134: a water level variation wider than the device's textures.

// risenMetres is the height every cell of the test's variation lifts the water by.
const risenMetres = 1

// A tide grid one column wider than the device's largest texture is readable (LevelVariation.Cells)
// and OffsetAt lifts the water by it, so floating things rise; the GPU must lift the surface too,
// as every other picture the renderers upload is fitted to the device. Uploaded as it is, the
// texture is refused and the water stays flat under things that float above it.
func TestATideGridWiderThanTheDevicesTexturesStillLiftsTheWater(test *testing.T) {
	test.Skip("hunter: a level variation wider than GL_MAX_TEXTURE_SIZE is uploaded as it is, refused, and the GPU's water stays flat while OffsetAt lifts it (severity 2, pre-existing)")
	openTestContext(test, lightTestSide, lightTestSide)
	var largestSide int32
	gl.GetIntegerv(gl.MAX_TEXTURE_SIZE, &largestSide)
	columns := int(largestSide) + 1
	world, lens := nightGround()
	variation := &scene.LevelVariation{MaximumX: 100, MaximumZ: 1, Columns: columns, Rows: 1,
		InPhase: slices.Repeat([]float32{risenMetres}, columns), InQuadrature: make([]float32, columns)}
	world.Environment.Water = &scene.Water{Level: -1, Size: 100, Variation: variation}
	if offset := variation.OffsetAt(50, 0.5); offset != risenMetres {
		test.Fatalf("OffsetAt gives %v, want %v", offset, risenMetres)
	}
	renderer, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.Shadows.Enabled = false
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	texture, _, _ := handles.In[SceneRenderer, uint32](&variation.GPU).Of(renderer.self)
	if texel := firstTexel(texture); texel != risenMetres {
		test.Errorf("the GPU's tide texture starts with %v, want %v (the device takes %d texels a side)", texel, risenMetres, largestSide)
	}
}
