package opengl

import (
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/go-gl/gl/v4.1-core/gl"
	"github.com/go-gl/glfw/v3.4/glfw"
)

// A tide copied from one already drawn (variant := *variation, with grids of its own) carries the
// original's handles in LevelVariation.GPU, as a mesh copied by value does in Mesh.GPU: it must get
// a texture of its own, not be drawn with the original's, which holds the original's grids.
func TestAVariationCopiedFromADrawnOneGetsATextureOfItsOwn(test *testing.T) {
	owner := handlesTestOwner(test)
	original := &scene.LevelVariation{MaximumX: 1, MaximumZ: 1, Columns: 2, Rows: 2,
		InPhase: []float32{0, 0, 0, 0}, InQuadrature: []float32{0, 0, 0, 0}}
	drawn := uploadVariation(owner, original)
	variant := *original
	variant.InPhase = []float32{1, 1, 1, 1}
	if texture := uploadVariation(owner, &variant); texture == drawn {
		test.Errorf("the variant was given the original's texture %d, which holds the original's grids", texture)
	}
}

// firstTexel is the first texel's first channel of a two-channel float texture in the current
// context.
func firstTexel(texture uint32) float32 {
	var width, height int32
	gl.BindTexture(gl.TEXTURE_2D, texture)
	gl.GetTexLevelParameteriv(gl.TEXTURE_2D, 0, gl.TEXTURE_WIDTH, &width)
	gl.GetTexLevelParameteriv(gl.TEXTURE_2D, 0, gl.TEXTURE_HEIGHT, &height)
	// GetTexImage writes the whole texture: room for all of it, two values a texel
	texels := make([]float32, max(2*int(width)*int(height), 2))
	gl.GetTexImage(gl.TEXTURE_2D, 0, gl.RG, gl.FLOAT, gl.Ptr(texels))
	gl.BindTexture(gl.TEXTURE_2D, 0)
	return texels[0]
}

// A water level variation changed while two windows draw it is uploaded again in both: the first
// renderer takes Dirty with ClearDirty, and the second tells the change by its texture's version.
// Each window must hold the new grid, not only the same as the other: a renderer that set Dirty
// to false without counting it (scene's change-mark contract) would leave the second window with
// the old one.
func TestALevelVariationChangedWhileTwoWindowsDrawItIsUploadedInBoth(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	firstWindow := glfw.GetCurrentContext()
	world, lens := nightGround()
	variation := &scene.LevelVariation{MaximumX: 1, MaximumZ: 1, Columns: 1, Rows: 1, InPhase: []float32{0}, InQuadrature: []float32{0}}
	world.Environment.Water = &scene.Water{Level: -1, Size: 100, Variation: variation}
	windows := []*glfw.Window{firstWindow, openSecondContext(test)}
	renderers := make([]*SceneRenderer, 0, len(windows))
	for _, window := range windows {
		window.MakeContextCurrent()
		renderer, err := NewSceneRenderer(overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		renderer.Shadows.Enabled = false
		renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
		renderers = append(renderers, renderer)
	}
	const changedInPhase = 1
	variation.InPhase[0], variation.Dirty = changedInPhase, true
	texels := make([]float32, len(windows))
	for index, window := range windows {
		window.MakeContextCurrent()
		renderers[index].Draw(world, lens, lightTestSide, lightTestSide, 0)
		texture, _, _ := handles.In[SceneRenderer, uint32](&variation.GPU).Of(renderers[index].self)
		texels[index] = firstTexel(texture)
	}
	firstWindow.MakeContextCurrent()
	for index, texel := range texels {
		if texel != changedInPhase {
			test.Errorf("window %d holds %v after the change; want %v", index, texel, float32(changedInPhase))
		}
	}
}

// risenMetres is the height every cell of the test's variation lifts the water by.
const risenMetres = 1

// A tide grid one column wider than the device's largest texture is readable (LevelVariation.Cells)
// and OffsetAt lifts the water by it, so floating things rise; the GPU must lift the surface too,
// as every other picture the renderers upload is fitted to the device. Uploaded as it is, the
// texture is refused and the water stays flat under things that float above it.
func TestATideGridWiderThanTheDevicesTexturesStillLiftsTheWater(test *testing.T) {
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
