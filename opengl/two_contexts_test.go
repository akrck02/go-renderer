package opengl

import (
	"image"
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"
	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 49: one scene drawn by two desktop renderers, each in a window of its own, so
// each in its own OpenGL context (GLFW shares none unless asked).

// openSecondContext opens another hidden window, with a context of its own, and makes it current.
func openSecondContext(test *testing.T) *glfw.Window {
	test.Helper()
	window, err := glfw.CreateWindow(texturedWidth, texturedHeight, "second", nil, nil)
	if err != nil {
		test.Skip("no second OpenGL 4.1 window: ", err)
	}
	test.Cleanup(window.Destroy)
	window.MakeContextCurrent()
	return window
}

// centrePixel is the pixel at the middle of the left quad of twoTintedQuads' frame.
func centrePixel() [4]byte {
	var pixel [4]byte
	gl.ReadPixels(texturedWidth/4, texturedHeight/2, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(&pixel[0]))
	return pixel
}

// The second window draws the scene as the first does: its renderer must not take the meshes'
// buffers (Mesh.GPU), made in the first context, for its own, where those names mean nothing.
func TestASceneDrawnInTwoWindowsLooksTheSameInBoth(test *testing.T) {
	first := newTextureTestRenderer(test)
	firstWindow := glfw.GetCurrentContext()
	world, lens := twoTintedQuads()
	first.Draw(world, lens, texturedWidth, texturedHeight, 0)
	want := centrePixel()
	openSecondContext(test)
	second, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	second.Shadows.Enabled = false
	second.Draw(world, lens, texturedWidth, texturedHeight, 0)
	if got := centrePixel(); got != want {
		test.Errorf("the second window shows %v where the first shows %v", got, want)
	}
	firstWindow.MakeContextCurrent()
	first.Draw(world, lens, texturedWidth, texturedHeight, 0)
	if got := centrePixel(); got != want {
		test.Errorf("after the second window drew, the first shows %v where it showed %v", got, want)
	}
}

// A sky image, a water level variation and the seabed's instances each get a texture or a batch
// in both windows' contexts, as meshes do, not one shared by both renderers; finding its own
// costs a later frame no allocation.
func TestASkyImageVariationAndSeabedInstancesHaveHandlesInEachWindow(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	firstWindow := glfw.GetCurrentContext()
	world, lens := nightGround()
	tile := world.Nodes[0]
	tile.Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}
	variation := &scene.LevelVariation{MaximumX: 1, MaximumZ: 1, Columns: 1, Rows: 1, InPhase: []float32{0}, InQuadrature: []float32{0}}
	world.Environment.Water = &scene.Water{Level: -1, Size: 100, Variation: variation}
	skyImage := &scene.SkyImage{Equirectangular: image.NewRGBA(image.Rect(0, 0, 2, 1))}
	sky := *scene.DefaultSky()
	sky.DayImage = skyImage
	world.Environment.Sky = &sky
	renderers := make([]*SceneRenderer, 0, 2)
	for _, makeCurrent := range []func(){firstWindow.MakeContextCurrent, func() { openSecondContext(test) }} {
		makeCurrent()
		renderer, err := NewSceneRenderer(overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		renderer.Shadows.Enabled = false
		renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
		renderers = append(renderers, renderer)
	}
	counts := map[string]int{
		"sky image":       len(*handles.In[SceneRenderer, uint32](&skyImage.GPU)),
		"level variation": len(*handles.In[SceneRenderer, uint32](&variation.GPU)),
		"seabed batch":    len(*handles.In[SceneRenderer, *instanceBatch](&tile.Instances.GPU)),
	}
	for thing, count := range counts {
		if count != len(renderers) {
			test.Errorf("the %s has handles in %d contexts; want %d", thing, count, len(renderers))
		}
	}
	second := renderers[1] // its context is current
	if allocations := testing.AllocsPerRun(5, func() { second.Draw(world, lens, lightTestSide, lightTestSide, 0) }); allocations != 0 {
		test.Errorf("a later frame in the second window allocated %v times", allocations)
	}
	firstWindow.MakeContextCurrent()
}
