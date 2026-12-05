package gles

import (
	"runtime"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 50: a mesh's buffers kept for each renderer through weak pointers (52ca4c8).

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
// one is unreachable but not yet collected, as a program that replaces its renderer does: the old
// buffers are then dropped by the next store that adds its own, which for this mesh is none until
// the next lost context, so they stay, with each split piece's vertices, however many frames and
// collections pass.
func TestAReplacedRenderersBuffersLeaveTheMeshOnceItIsCollected(test *testing.T) {
	test.Skip("hunter: a renderer replaced before a collection leaves its buffers on every mesh until the next lost context (severity 1, regression round 50 / 52ca4c8)")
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
	if contexts := mesh.GPU.(*meshOnContexts); len(*contexts) != 1 {
		test.Errorf("the mesh keeps buffers for %d contexts after the old renderer was collected, want 1", len(*contexts))
	}
}
