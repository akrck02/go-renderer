package sceneplan

import (
	"runtime"
	"testing"
	"weak"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// forgettingStore is a handleStore that can also free a batch, as the OpenGL backend's can, and
// counts what it frees: what it made and has not freed is still on the GPU.
type forgettingStore struct {
	handleStore
	forgotten map[any]bool
}

func (store *forgettingStore) ForgetBatch(handle any) {
	if store.forgotten == nil {
		store.forgotten = map[any]bool{}
	}
	store.forgotten[handle] = true
}

// stillHeld is how many of the handles the store made have not been freed.
func (store *forgettingStore) stillHeld() int {
	return store.made - len(store.forgotten)
}

// A group of instances removed from the scene for good (a level left behind) must not leave its
// batches on the GPU until the renderer is released: a sweep lets the group go, and once no group
// has taken its batches over by the next one, a store that can free them is told to.
func TestAGroupGoneForGoodHasItsBatchesFreed(test *testing.T) {
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: cube(2), Instances: inFrontOfTheCamera()}}
	store := &forgettingStore{}
	planner := NewPlanner(store)
	planAndDraw(planner, world)
	if store.made == 0 {
		test.Fatal("the group made no batches")
	}
	world.Nodes = nil
	for range 4 * framesBetweenSweeps {
		planAndDraw(planner, world)
	}
	if held := store.stillHeld(); held != 0 {
		test.Fatalf("%d of the %d batches of a group gone for good are still held", held, store.made)
	}
}

// A group that comes back soon after it was swept (the camera turned away for a moment) still
// takes over its old batches, so freeing does not cost new buffers on every glance.
func TestAGroupBackSoonAfterASweepReusesItsBatches(test *testing.T) {
	node := &scene.Node{Transform: graphics.Identity(), Mesh: cube(2), Instances: inFrontOfTheCamera()}
	world := scene.New()
	store := &forgettingStore{}
	planner := NewPlanner(store)
	const returns = 5
	for range returns {
		world.Nodes = []*scene.Node{node}
		planAndDraw(planner, world)
		world.Nodes = nil
		for range framesBetweenSweeps + 1 {
			planAndDraw(planner, world)
		}
	}
	if store.made != 1 {
		test.Fatalf("a group back %d times within a sweep made %d batch handles, want 1 reused", returns, store.made)
	}
}

// A mesh whose simpler versions are taken away draws fewer levels: the batches of the levels gone
// are freed, not dropped with their buffers still on the GPU.
func TestABatchOfALevelTakenAwayIsFreed(test *testing.T) {
	mesh := cube(2)
	mesh.Details = []scene.DetailLevel{{Mesh: litTriangle(), ScreenSize: 0.5}}
	instances := inFrontOfTheCamera()
	instances.Transforms = append(instances.Transforms, graphics.Translate(graphics.Vector{0, 0, -200, 0}))
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: mesh, Instances: instances}}
	store := &forgettingStore{}
	planner := NewPlanner(store)
	planAndDraw(planner, world)
	if store.made < 2 {
		test.Fatalf("a mesh with two levels, near and far, made %d batches", store.made)
	}
	mesh.Details = nil
	planAndDraw(planner, world)
	if held := store.stillHeld(); held != 1 {
		test.Fatalf("%d batches held for a mesh of one level, want 1", held)
	}
}

// On the backends that merge instances (OpenGL ES 2, the 3DS) a batch's buffers belong to its
// merged meshes, freed when the collector takes them: a group gone for good must let them go.
func TestTheMergedMeshesOfAGroupGoneForGoodAreLetGo(test *testing.T) {
	planner := NewPlanner(MergingStore{})
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: litTriangle(), Instances: inFrontOfTheCamera()}}
	drawn := planAndMerge(planner, world)
	if len(drawn) == 0 {
		test.Fatal("the group was not drawn")
	}
	merged := weak.Make(drawn[0].Handle.(*MergedBatch).merged[0])
	drawn = nil
	world.Nodes = nil
	for range 4 * framesBetweenSweeps {
		planAndMerge(planner, world)
	}
	runtime.GC()
	if merged.Value() != nil {
		test.Fatal("a merged mesh of a group gone for good is still held, and its buffers with it")
	}
	runtime.KeepAlive(planner)
}
