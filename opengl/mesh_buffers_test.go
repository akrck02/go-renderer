package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/internal/collectortest"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/go-gl/gl/v4.1-core/gl"
	"github.com/go-gl/glfw/v3.4/glfw"
)

// framesUntilPlannerLetsGo is past two of the planner's sweeps (sceneplan's framesBetweenSweeps,
// 60), after which it holds no mesh the frames no longer draw.
const framesUntilPlannerLetsGo = 2*60 + 2

// A mesh the program replaced is deleted from the GPU once it is collected: its vertex array and
// buffers name nothing any more, rather than staying for as long as the context lives.
func TestAReplacedMeshIsDeletedFromTheGPU(test *testing.T) {
	collectortest.Settle(test) // cleanups left by earlier tests do not eat into this one's wait
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	buffers, _, found := (*handles.In[SceneRenderer, *meshBuffers](&world.Nodes[0].Mesh.GPU)).Of(renderer.self)
	if !found {
		test.Fatal("the first quad has no buffers")
	}
	old := *buffers
	world.Nodes = []*scene.Node{texturedQuad(1.1, world.Nodes[1].Mesh.Material)}
	for range framesUntilPlannerLetsGo {
		renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	}
	deleted := collectortest.WaitFor(func() bool {
		return !gl.IsVertexArray(old.vertexArray) && !gl.IsBuffer(old.vertexBuffer) && !gl.IsBuffer(old.indexBuffer)
	}, func() { renderer.Draw(world, lens, texturedWidth, texturedHeight, 0) })
	if !deleted {
		test.Error("a replaced mesh's vertex array and buffers are still on the GPU")
	}
	if old.uvBuffer != 0 && gl.IsBuffer(old.uvBuffer) {
		test.Error("a replaced mesh's UV buffer is still on the GPU")
	}
}

// A program that builds a mesh again writes the new value over the old one (*terrain =
// *rebuilt), keeping the pointer its nodes hold. The value written carries no handles, or another
// mesh's, so the next draw makes new buffers for it; the ones made before stay on the GPU, owed
// only to the collection of a mesh that is still in use, and every rebuild adds a set.
func TestAMeshWrittenOverInPlaceLetsGoOfItsOldBuffers(test *testing.T) {
	test.Skip("hunter: a mesh written over in place keeps its old buffers on the GPU until it is collected (round 206)")
	owner := handlesTestOwner(test)
	terrain := &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 0, 1}, Indices: []uint32{0, 1, 2}}
	before := uploadMesh(owner, terrain)
	*terrain = scene.Mesh{Positions: []float32{0, 0, 0, 2, 0, 0, 0, 0, 2}, Indices: []uint32{0, 1, 2}, Dirty: true}
	after := uploadMesh(owner, terrain)
	if after != before && gl.IsBuffer(before.vertexBuffer) {
		test.Errorf("the old vertex buffer %d is still on the GPU beside the new %d", before.vertexBuffer, after.vertexBuffer)
	}
}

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

// A frame of two scenes (DrawIn) deletes the mesh and picture one of them let go of, once
// collected, as a frame of one does.
func TestTwoScenesInOneFrameDeleteTheMeshesAndPicturesTheyLetGoOf(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	top, lens := twoTintedQuads()
	bottom, _ := twoTintedQuads()
	drawBoth := func() {
		renderer.DrawIn(top, lens, halfAreas[0], 0)
		renderer.DrawIn(bottom, lens, halfAreas[1], 0)
	}
	drawBoth()
	buffers, _, found := (*handles.In[SceneRenderer, *meshBuffers](&top.Nodes[0].Mesh.GPU)).Of(renderer.self)
	if !found {
		test.Fatal("the top scene's first quad has no buffers")
	}
	old := *buffers
	material := top.Nodes[0].Mesh.Material
	uploaded, _, _ := renderer.textures.textures.Find(material.Texture)
	if uploaded == nil {
		test.Fatal("the top scene's picture has no texture")
	}
	oldTexture := uploaded.Handle
	top.Nodes = []*scene.Node{texturedQuad(1.1, &scene.Material{Texture: &scene.Texture{Picture: draw2d.NewBlankImage(4, 4)}})}
	material = nil
	for range framesUntilPlannerLetsGo {
		drawBoth()
	}
	gone := collectortest.WaitFor(func() bool {
		return !gl.IsVertexArray(old.vertexArray) && !gl.IsBuffer(old.vertexBuffer) && !gl.IsTexture(oldTexture)
	}, drawBoth)
	if !gone {
		test.Errorf("the replaced mesh (vertex array %v) or picture (texture %v) is still on the GPU",
			gl.IsVertexArray(old.vertexArray), gl.IsTexture(oldTexture))
	}
}

// A mesh a program changes every frame (water, a flag in the wind, a growing trail) is uploaded
// every frame. Its vertices are packed into a slice the renderer keeps, so the frame makes no
// garbage for it, as gles' meshStore does.
func TestAMeshChangedEveryFrameIsUploadedWithoutGarbage(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	mesh := world.Nodes[0].Mesh
	changeAndDraw := func() {
		mesh.Positions[1] += 0.001
		mesh.Dirty = true
		renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	}
	changeAndDraw()
	if allocations := testing.AllocsPerRun(5, changeAndDraw); allocations != 0 {
		test.Errorf("a frame that uploads a changed mesh allocated %v times", allocations)
	}
}
