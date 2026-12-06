package gles

import (
	"runtime"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 48: a scene's meshes drawn by two renderers that both live (two canvases on a
// page, a main view and a small map), each in its own graphics context.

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
