package gles

import (
	"runtime"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// Mesh.GPU is the backends' to write ("backend handle"), but it is an exported field of a struct a
// program may copy: a variant made from a mesh already drawn (variant := *mesh, a new shape or
// material) carries the original's handles and version. The renderer then finds buffers for the
// variant that hold the original's shape and uploads nothing, so the variant is drawn as the
// original. A mesh the renderer has never drawn is uploaded, whatever it was copied from.
func TestAVariantCopiedFromADrawnMeshIsUploadedWithItsOwnShape(test *testing.T) {
	fake := newRecorder()
	renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	world, lens := markedFloor()
	renderer.Draw(world, lens, 640, 480)
	variant := *world.Nodes[0].Mesh
	variant.Positions = []float32{-5, 0, -5, -5, 0, 5, 5, 0, 5}
	variant.Indices = []uint32{0, 1, 2}
	world.Nodes = append(world.Nodes, &scene.Node{Name: "variant", Mesh: &variant})
	fake.forget()
	renderer.Draw(world, lens, 640, 480)
	if uploads := fake.bufferUploads[ElementArrayBuffer]; uploads != 1 {
		test.Errorf("index uploads = %d on the frame the variant first appears, want its own once", uploads)
	}
}

// bufferCounter counts the buffers a context made.
type bufferCounter struct {
	*recorder
	made int
}

func (fake *bufferCounter) CreateBuffer() Buffer {
	fake.made++
	return fake.recorder.CreateBuffer()
}

// Two live renderers drawing the same scene frame after frame make each mesh's buffers once, in
// each context: a mesh remembers one renderer's buffers (Mesh.GPU), so the other takes it for a
// mesh from a lost context and makes new ones, every frame, never deleting the old.
func TestTwoLiveRenderersOfOneSceneMakeEachMeshsBuffersOnce(test *testing.T) {
	contexts := []*bufferCounter{{recorder: newRecorder()}, {recorder: newRecorder()}}
	var renderers []*SceneRenderer
	for _, context := range contexts {
		renderer, err := NewSceneRenderer(context, overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		renderers = append(renderers, renderer)
	}
	_, _, lens := newTexturedScene(test)
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: gridMesh(10)}}
	world.Nodes[0].Mesh.Material = &scene.Material{BaseColor: graphics.Vector{1, 1, 1, 1}}
	for range 2 {
		for _, renderer := range renderers {
			renderer.Draw(world, lens, 640, 480)
		}
	}
	before := []int{contexts[0].made, contexts[1].made}
	for range 10 {
		for _, renderer := range renderers {
			renderer.Draw(world, lens, 640, 480)
		}
	}
	for index, context := range contexts {
		if made := context.made - before[index]; made != 0 {
			test.Errorf("context %d made %d buffers in ten frames of an unchanged scene", index, made)
		}
	}
}

// A mesh changed (Dirty) while two renderers draw it is sent again to both contexts: the first
// renderer to see the mark must not leave the other drawing the old vertices.
func TestAChangedMeshIsSentAgainToEveryLiveRenderer(test *testing.T) {
	fakes := []*recorder{newRecorder(), newRecorder()}
	var renderers []*SceneRenderer
	for _, fake := range fakes {
		renderer, err := NewSceneRenderer(fake, overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		renderers = append(renderers, renderer)
	}
	_, _, lens := newTexturedScene(test)
	world := scene.New()
	mesh := gridMesh(10)
	mesh.Material = &scene.Material{BaseColor: graphics.Vector{1, 1, 1, 1}}
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: mesh}}
	for _, renderer := range renderers {
		renderer.Draw(world, lens, 640, 480)
	}
	before := []int{fakes[0].bufferUploads[ElementArrayBuffer], fakes[1].bufferUploads[ElementArrayBuffer]}
	mesh.Dirty = true
	for _, renderer := range renderers {
		renderer.Draw(world, lens, 640, 480)
	}
	for index, fake := range fakes {
		if fake.bufferUploads[ElementArrayBuffer] == before[index] {
			test.Errorf("renderer %d did not send the changed mesh again", index)
		}
	}
}

// A renderer that is gone (its context lost, a new one made) leaves its buffers behind only until
// another renderer draws the mesh: a mesh does not collect one set of buffers per lost context.
func TestAGoneRenderersBuffersAreDroppedFromTheMesh(test *testing.T) {
	_, _, lens := newTexturedScene(test)
	world := scene.New()
	mesh := gridMesh(10)
	mesh.Material = &scene.Material{BaseColor: graphics.Vector{1, 1, 1, 1}}
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: mesh}}
	for range 3 {
		renderer, err := NewSceneRenderer(newRecorder(), overlay.Fonts{})
		if err != nil {
			test.Fatal(err)
		}
		renderer.Draw(world, lens, 640, 480)
		runtime.GC() // the renderer is no longer reachable: its store's weak pointer clears
	}
	if contexts := handles.Kept[meshStore, *meshBuffers](&mesh.GPU); len(*contexts) != 1 {
		test.Errorf("the mesh keeps buffers for %d contexts, want only the last one", len(*contexts))
	}
}

// onlyBuffersOf is a mesh's buffers in the one context that drew it.
func onlyBuffersOf(test *testing.T, mesh *scene.Mesh) *meshBuffers {
	test.Helper()
	contexts := handles.Kept[meshStore, *meshBuffers](&mesh.GPU)
	if contexts == nil || len(*contexts) != 1 {
		test.Fatalf("the mesh is on %v contexts, want one", contexts)
	}
	return (*contexts)[0].Handle
}

// newCountedRenderer is a renderer whose context counts the buffers it makes.
func newCountedRenderer(test *testing.T) (*SceneRenderer, *bufferCounter) {
	test.Helper()
	context := &bufferCounter{recorder: newRecorder()}
	renderer, err := NewSceneRenderer(context, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	return renderer, context
}

// oneMeshScene is a scene of one white grid mesh.
func oneMeshScene() (*scene.Scene, *scene.Mesh) {
	world := scene.New()
	mesh := gridMesh(10)
	mesh.Material = &scene.Material{BaseColor: graphics.Vector{1, 1, 1, 1}}
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: mesh}}
	return world, mesh
}

// A renderer that keeps drawing while others come, draw the same mesh and are collected makes
// no buffers again, and each newcomer makes its own: a new store, even at a reused address, never
// takes a gone store's buffers for its own.
func TestRenderersComingAndGoingLeaveTheSurvivorsBuffersAlone(test *testing.T) {
	_, _, lens := newTexturedScene(test)
	world, _ := oneMeshScene()
	survivor, survivorContext := newCountedRenderer(test)
	survivor.Draw(world, lens, 640, 480)
	before := survivorContext.made
	for range 20 {
		visitor, visitorContext := newCountedRenderer(test)
		visitor.Draw(world, lens, 640, 480)
		if visitorContext.made == 0 {
			test.Fatal("a new renderer drew the mesh with buffers it did not make")
		}
		runtime.GC()
		survivor.Draw(world, lens, 640, 480)
	}
	if made := survivorContext.made - before; made != 0 {
		test.Errorf("the surviving renderer made %d buffers again while others came and went", made)
	}
}

// A changed mesh is sent again to a renderer that did not draw it while it changed: the mark the
// first renderer cleared is not lost to one that draws the mesh frames later.
func TestAMeshChangedWhileARendererPausedIsSentAgainWhenItDraws(test *testing.T) {
	_, _, lens := newTexturedScene(test)
	world, mesh := oneMeshScene()
	first, _ := newCountedRenderer(test)
	paused, pausedContext := newCountedRenderer(test)
	first.Draw(world, lens, 640, 480)
	paused.Draw(world, lens, 640, 480)
	before := pausedContext.bufferUploads[ElementArrayBuffer]
	mesh.Dirty = true
	for range 3 {
		first.Draw(world, lens, 640, 480)
	}
	paused.Draw(world, lens, 640, 480)
	if pausedContext.bufferUploads[ElementArrayBuffer] == before {
		test.Error("the paused renderer draws the mesh as it was before it changed")
	}
}

// A renderer made again after a lost context (Android's fresh frame) draws the mesh while the old
// one is unreachable but not yet collected, as a program that replaces its renderer does: once
// the old one is collected, the next draw of the mesh drops its buffers, so a phone that goes to
// the background many times does not pile them up on every mesh.
func TestAReplacedRenderersBuffersLeaveTheMeshOnceItIsCollected(test *testing.T) {
	_, _, lens := newTexturedScene(test)
	world, mesh := oneMeshScene()
	old, _ := newCountedRenderer(test)
	old.Draw(world, lens, 640, 480)
	replacement, _ := newCountedRenderer(test)
	replacement.Draw(world, lens, 640, 480)
	runtime.KeepAlive(old) // collected only after the replacement's first frame, as on a phone
	for range 10 {
		runtime.GC()
		replacement.Draw(world, lens, 640, 480)
	}
	if contexts := handles.Kept[meshStore, *meshBuffers](&mesh.GPU); len(*contexts) != 1 {
		test.Errorf("the mesh keeps buffers for %d contexts after the old renderer was collected, want 1", len(*contexts))
	}
}

// Drawing a mesh that two live renderers share allocates nothing per frame: looking for buffers
// of gone renderers on every draw is in place.
func TestAMeshSharedByTwoRenderersIsDrawnWithoutAllocating(test *testing.T) {
	_, _, lens := newTexturedScene(test)
	world, _ := oneMeshScene()
	first, err := NewSceneRenderer(quietRecorder{newRecorder()}, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	second, err := NewSceneRenderer(quietRecorder{newRecorder()}, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	first.Draw(world, lens, 640, 480)
	second.Draw(world, lens, 640, 480)
	if allocations := testing.AllocsPerRun(10, func() { second.Draw(world, lens, 640, 480) }); allocations != 0 {
		test.Errorf("a frame of a shared mesh allocates %v times, want 0", allocations)
	}
	runtime.KeepAlive(first)
}
