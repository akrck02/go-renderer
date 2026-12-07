package opengl

import (
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/internal/collectortest"
	"github.com/akrck02/go-renderer/internal/handles"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 231: a88's Release says "a mesh or batch is deleted once whichever comes first,
// its collection or Release", but only meshes are deleted when collected. The seabed map draws a
// set of instances whole, in a batch kept in Instances.GPU; nothing deletes it when the program
// replaces the set, and the renderer's made.batches now holds it too, so a program that builds
// its instances anew (a forest grown again, a field replanted) keeps every old batch's vertex
// array and instance buffer on the GPU, and its memory in Go, until the renderer is released.

// A set of instances the program replaced is deleted from the GPU once it is collected, as a
// replaced mesh is.
func TestAReplacedSetOfInstancesIsDeletedFromTheGPU(test *testing.T) {
	test.Skip("hunter: a batch of instances is deleted only by Release, never when its set is collected (round 231)")
	collectortest.Settle(test)
	openTestContext(test, lightTestSide, lightTestSide)
	renderer, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(renderer.Release)
	renderer.Shadows.Enabled = false
	world, camera := nightGround()
	world.Environment.Water = &scene.Water{Level: -1, Size: 100}
	tile := world.Nodes[0]
	tile.Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}
	renderer.Draw(world, camera, lightTestSide, lightTestSide, 0)
	batch, _, found := (*handles.In[SceneRenderer, *instanceBatch](&tile.Instances.GPU)).Of(renderer.self)
	if !found {
		test.Fatal("the seabed map made no batch for the tile's instances")
	}
	old := *batch
	batch = nil
	tile.Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Translate(graphics.Vector{1, 0, 0, 0})}}
	for range framesUntilPlannerLetsGo {
		renderer.Draw(world, camera, lightTestSide, lightTestSide, 0)
	}
	deleted := collectortest.WaitFor(func() bool {
		return !gl.IsVertexArray(old.vertexArray) && !gl.IsBuffer(old.instanceBuffer)
	}, func() { renderer.Draw(world, camera, lightTestSide, lightTestSide, 0) })
	if !deleted {
		test.Errorf("a replaced set's batch is still on the GPU, and %d batches are kept for Release", len(renderer.made.batches))
	}
}
