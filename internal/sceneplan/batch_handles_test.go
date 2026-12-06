package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// handleStore is a BatchStore that makes a new handle only when it is given none, and counts them:
// each stands for GPU buffers a backend made and must free or reuse.
type handleStore struct{ made int }

func (store *handleStore) FillBatch(handle any, _ *scene.Mesh, packed []float32) any {
	if handle != nil {
		return handle
	}
	store.made++
	count := len(packed) / FloatsPerInstance
	return &count
}
func (*handleStore) RewriteInstances(any, int, []float32) {}

func TestRebuildingAnInstanceGridHandsItsBatchesBackToTheStore(test *testing.T) {
	instances := &scene.Instances{Transforms: []graphics.Matrix{graphics.Translate(graphics.Vector{0, 0, -10, 0})}}
	node := &scene.Node{Mesh: cube(2), Instances: instances}
	world := scene.New()
	world.Nodes = []*scene.Node{node}
	store := &handleStore{}
	planner := NewPlanner(store)
	for range 10 {
		instances.Transforms[0] = graphics.Translate(graphics.Vector{0, 0, -10, 0})
		instances.Dirty = true // a simulation that moves its instances every frame
		if drawn := instancesDrawn(planner, world, node); drawn != 1 {
			test.Fatalf("%d instances drawn, wanted 1", drawn)
		}
	}
	if store.made != 1 {
		test.Fatalf("ten frames of one batch made %d handles, wanted 1 reused", store.made)
	}
}

// A program may give an instanced node a new mesh every frame (a field grown again as it is
// edited). The batches drawn with the old mesh go on with the new one, so the backend reuses
// its buffers instead of making a set every frame.
func TestANodeGivenANewMeshEveryFrameKeepsItsBatches(test *testing.T) {
	const frames = 100
	instances := &scene.Instances{Transforms: []graphics.Matrix{graphics.Translate(graphics.Vector{0, 0, -10, 0})}}
	node := &scene.Node{Mesh: cube(2), Instances: instances}
	world := scene.New()
	world.Nodes = []*scene.Node{node}
	store := &handleStore{}
	planner := NewPlanner(store)
	for range frames {
		node.Mesh = cube(2)
		if drawn := instancesDrawn(planner, world, node); drawn != 1 {
			test.Fatalf("%d instances drawn, wanted 1", drawn)
		}
	}
	if store.made != 1 {
		test.Fatalf("%d frames, each with a new mesh, made %d handles, wanted 1 reused", frames, store.made)
	}
}
