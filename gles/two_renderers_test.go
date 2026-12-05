package gles

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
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
	test.Skip("hunter: Mesh.GPU holds one store's buffers, so two live renderers make new buffers for every mesh in every frame and never delete them (severity 3)")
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
