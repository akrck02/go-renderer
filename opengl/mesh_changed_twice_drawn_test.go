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
// it clears Dirty, and the second, which keeps buffers of its own now, finds them and no mark,
// and goes on drawing the old vertices. gles marks every context's buffers stale; opengl does not.
func TestAMeshChangedWhileTwoWindowsDrawItIsDrawnChangedInBoth(test *testing.T) {
	test.Skip("hunter: a mesh changed while two windows draw it keeps its old vertices in the window that draws second (severity 2, regression round 54 / 67b51fe)")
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
	texels := make([]float32, 2)
	gl.BindTexture(gl.TEXTURE_2D, texture)
	gl.GetTexImage(gl.TEXTURE_2D, 0, gl.RG, gl.FLOAT, gl.Ptr(texels))
	gl.BindTexture(gl.TEXTURE_2D, 0)
	return texels[0]
}

// A water level variation changed while two windows draw it is uploaded again in both: the first
// renderer clears Dirty, and the second keeps its texture of the old variation.
func TestALevelVariationChangedWhileTwoWindowsDrawItIsUploadedInBoth(test *testing.T) {
	test.Skip("hunter: a level variation changed while two windows draw it keeps its old texture in the window that draws second (severity 2, regression round 54 / 67b51fe)")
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
	variation.InPhase[0], variation.Dirty = 1, true
	texels := make([]float32, len(windows))
	for index, window := range windows {
		window.MakeContextCurrent()
		renderers[index].Draw(world, lens, lightTestSide, lightTestSide, 0)
		texture, _ := handles.In[SceneRenderer, uint32](&variation.GPU).Of(renderers[index].self)
		texels[index] = firstTexel(texture)
	}
	firstWindow.MakeContextCurrent()
	if texels[0] != texels[1] {
		test.Errorf("the windows hold %v after the change; want the same in both", texels)
	}
}
