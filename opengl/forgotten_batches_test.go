package opengl

import (
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// framesForASweptGroupToBeFreed is enough frames, at the planner's one sweep a second, for a group
// left out of the scene to be swept and its batches freed when no group takes them over.
const framesForASweptGroupToBeFreed = 300

// A forest removed from the scene for good (a level left behind) must not keep its instance
// batches' vertex arrays and buffers on the GPU until the renderer is released.
func TestTheBatchesOfAnInstancedGroupGoneForGoodAreDeleted(test *testing.T) {
	renderer := newTextureTestRenderer(test)
	world, lens := twoTintedQuads()
	world.Nodes = append(world.Nodes, &scene.Node{Transform: graphics.Identity(), Mesh: world.Nodes[0].Mesh,
		Instances: &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}})
	renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	var vertexArrays []uint32
	for batch := range renderer.made.batches {
		vertexArrays = append(vertexArrays, batch.vertexArray)
	}
	if len(vertexArrays) == 0 {
		test.Fatal("the instanced node made no batch")
	}
	world.Nodes = world.Nodes[:2]
	for range framesForASweptGroupToBeFreed {
		renderer.Draw(world, lens, texturedWidth, texturedHeight, 0)
	}
	for _, vertexArray := range vertexArrays {
		if gl.IsVertexArray(vertexArray) {
			test.Errorf("vertex array %d of a group gone for good is still on the GPU", vertexArray)
		}
	}
	if left := len(renderer.made.batches); left != 0 {
		test.Errorf("the renderer still counts %d batches of a group gone for good", left)
	}
	renderer.Release()
}
