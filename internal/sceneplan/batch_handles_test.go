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
	test.Skip("hunter: a grid built again (Instances.Dirty, or a new mesh box) drops its batches' handles and asks the store for new ones, so OpenGL makes a new vertex array and buffer each time and never frees the old (severity 3)")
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
