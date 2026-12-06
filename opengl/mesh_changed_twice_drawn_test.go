package opengl

import (
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"
	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 54: one scene in two windows after the per-renderer handles (67b51fe).

// A mesh changed while two windows draw it is drawn changed in both: the first renderer to upload
// it clears Dirty, so the second tells the change by the version its own buffers hold.
func TestAMeshChangedWhileTwoWindowsDrawItIsDrawnChangedInBoth(test *testing.T) {
	first := newTextureTestRenderer(test)
	firstWindow := glfw.GetCurrentContext()
	world, lens := twoTintedQuads()
	first.Draw(world, lens, texturedWidth, texturedHeight, 0)
	secondWindow := openSecondContext(test)
	second, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	second.Shadows.Enabled = false
	second.Draw(world, lens, texturedWidth, texturedHeight, 0)
	mesh := world.Nodes[0].Mesh // the left quad, raised off the pixel the test reads
	mesh.Positions = []float32{-1, 0.5, 0, 1, 0.5, 0, 1, 1, 0, -1, 1, 0}
	mesh.Dirty = true
	firstWindow.MakeContextCurrent()
	first.Draw(world, lens, texturedWidth, texturedHeight, 0)
	want := centrePixel()
	secondWindow.MakeContextCurrent()
	second.Draw(world, lens, texturedWidth, texturedHeight, 0)
	if got := centrePixel(); got != want {
		test.Errorf("the second window shows %v where the first, which drew the change, shows %v", got, want)
	}
	firstWindow.MakeContextCurrent()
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
