package sceneplan

import (
	"runtime"
	"testing"
	"weak"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// A group of instances removed from the scene for good (a level left behind) must not leave its
// batches on the GPU until the renderer is released: a sweep lets the group go, and once no group
// has taken its batches over by the next one, a store that can free them is told to.
func TestAGroupGoneForGoodHasItsBatchesFreed(test *testing.T) {
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: cube(2), Instances: inFrontOfTheCamera()}}
	store := &handleStore{}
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
	store := &handleStore{}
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

// On OpenGL ES 2, which draws instances merged, a batch's buffers belong to its merged meshes,
// freed when the collector takes them: a group gone for good must let them go.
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

// handleStore is a BatchStore that makes a new handle only when it is given none, and counts what
// it makes and frees: each handle stands for GPU buffers a backend made and must free or reuse.
type handleStore struct {
	made      int
	forgotten map[any]bool
}

func (store *handleStore) FillBatch(handle any, _ *scene.Mesh, packed []float32) any {
	if handle != nil {
		return handle
	}
	store.made++
	count := len(packed) / FloatsPerInstance
	return &count
}
func (*handleStore) RewriteInstances(any, int, []float32) {}

func (store *handleStore) ForgetBatch(handle any) {
	if store.forgotten == nil {
		store.forgotten = map[any]bool{}
	}
	store.forgotten[handle] = true
}

// stillHeld is how many of the handles the store made have not been freed.
func (store *handleStore) stillHeld() int {
	return store.made - len(store.forgotten)
}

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

// planAndMerge plans a frame and merges each instanced batch, as a backend without instancing does.
func planAndMerge(planner *Planner, world *scene.Scene) []Batch {
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	var drawn []Batch
	for _, command := range frame.Commands {
		if command.Node.Instances == nil {
			planner.MeshToDraw(command, frame.View)
			continue
		}
		for _, batch := range planner.InstanceBatches(command, frame.View, MainPass) {
			if merged, isMerged := batch.Handle.(*MergedBatch); isMerged && batch.Count > 0 {
				merged.MergedFor(batch.Mesh, batch.Count)
				drawn = append(drawn, batch)
			}
		}
	}
	return drawn
}

// The spare selections a sweep keeps for their handles must not keep the swept group's mesh: on
// OpenGL ES 2, which draws instances merged, the handle is a MergedBatch.
func TestASweptMergedGroupLetsItsMeshGo(test *testing.T) {
	planner := NewPlanner(MergingStore{})
	mesh := litTriangle()
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: mesh, Instances: inFrontOfTheCamera()}}
	if drawn := planAndMerge(planner, world); len(drawn) == 0 {
		test.Fatal("the group was not drawn")
	}
	forgotten := weak.Make(mesh)
	mesh = nil
	world.Nodes = nil
	for range 3 * framesBetweenSweeps {
		planAndMerge(planner, world)
	}
	runtime.GC()
	if forgotten.Value() != nil {
		test.Fatal("a swept group's mesh is still held by the planner's spare batches")
	}
	runtime.KeepAlive(planner)
}

// A spare selection taken over by a group whose mesh has more levels draws that group's own
// meshes, every instance once.
func TestASpareSelectionServesAGroupWithMoreLevels(test *testing.T) {
	planner := NewPlanner(MergingStore{})
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: litTriangle(), Instances: inFrontOfTheCamera()}}
	planAndMerge(planner, world)
	world.Nodes = nil
	for range 3 * framesBetweenSweeps {
		planAndMerge(planner, world)
	}
	detailed := cube(2)
	detailed.Details = []scene.DetailLevel{{Mesh: litTriangle(), ScreenSize: 0.5}, {Mesh: litTriangle(), ScreenSize: 0.1}}
	instances := inFrontOfTheCamera()
	instances.Transforms = append(instances.Transforms, graphics.Translate(graphics.Vector{0, 0, -60, 0}))
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: detailed, Instances: instances}}
	total := 0
	for _, batch := range planAndMerge(planner, world) {
		total += batch.Count
		isOwnLevel := false
		for level := range detailed.LevelCount() {
			isOwnLevel = isOwnLevel || batch.Mesh == detailed.Level(level)
		}
		if !isOwnLevel {
			test.Fatalf("a batch is drawn with %v, not a level of the group's mesh", batch.Mesh)
		}
	}
	if total != len(instances.Transforms) {
		test.Fatalf("%d instances drawn, want %d", total, len(instances.Transforms))
	}
}

// A spare merged batch that forgot its mesh merges the new group's mesh, not an empty one.
func TestASpareMergedBatchMergesItsNewGroupsMesh(test *testing.T) {
	planner := NewPlanner(MergingStore{})
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: litTriangle(), Instances: inFrontOfTheCamera()}}
	planAndMerge(planner, world)
	world.Nodes = nil
	for range 3 * framesBetweenSweeps {
		planAndMerge(planner, world)
	}
	mesh := cube(2)
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: mesh, Instances: inFrontOfTheCamera()}}
	drawn := planAndMerge(planner, world)
	if len(drawn) != 1 {
		test.Fatalf("%d batches drawn, want 1", len(drawn))
	}
	merged := drawn[0].Handle.(*MergedBatch).MergedFor(drawn[0].Mesh, drawn[0].Count)[0]
	if merged.VertexCount() != mesh.VertexCount() || len(merged.Indices) != len(mesh.Indices) {
		test.Fatalf("the merged mesh has %d vertices and %d indices, the cube %d and %d",
			merged.VertexCount(), len(merged.Indices), mesh.VertexCount(), len(mesh.Indices))
	}
}

// movedInstanceNode is a node of ten instances of a unit triangle, in a row along x.
func movedInstanceNode() *scene.Node {
	mesh := &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2}}
	instances := &scene.Instances{}
	for index := range 10 {
		instances.Transforms = append(instances.Transforms, graphics.Translate(graphics.Vector{float32(index), 0, 0, 0}))
	}
	return &scene.Node{Transform: graphics.Identity(), Mesh: mesh, Instances: instances}
}

// cellReaches tells whether the cell holding an instance reaches out to x along the x axis.
func cellReaches(planner *Planner, node *scene.Node, instance int, x float32) bool {
	detail := planner.instancedDetailFor(node)
	cell := detail.grid.cells[detail.grid.cellOf[instance]]
	return cell.bounds.maximum[0] >= x
}

// An instance a simulation moved and marked changed is moved in both renderers' plans: the first
// renderer's planner must not take the mark from the second, which would go on culling and
// batching the instance where it was.
func TestAnInstanceMarkedChangedIsMovedInBothRenderersPlans(test *testing.T) {
	node := movedInstanceNode()
	first, second := NewPlanner(MergingStore{}), NewPlanner(MergingStore{})
	first.instancedDetailFor(node)
	second.instancedDetailFor(node)
	node.Instances.Transforms[3] = graphics.Translate(graphics.Vector{500, 0, 0, 0})
	node.Instances.MarkChanged(3)
	for index, planner := range []*Planner{first, second} {
		if !cellReaches(planner, node, 3, 500) {
			test.Errorf("planner %d of 2 keeps the moved instance's cell short of x = 500", index+1)
		}
	}
}

// BenchmarkTwoRenderersApplyingAThousandMovedInstances is a frame of a simulation that moves a
// thousand of a forest's instances, planned by two renderers, each applying the moves to its grid.
func BenchmarkTwoRenderersApplyingAThousandMovedInstances(benchmark *testing.B) {
	const moved, spacing = 1000, 87
	mesh := &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2}}
	node := &scene.Node{Transform: graphics.Identity(), Mesh: mesh, Instances: forest(moved * spacing)}
	first, second := NewPlanner(MergingStore{}), NewPlanner(MergingStore{})
	first.instancedDetailFor(node)
	second.instancedDetailFor(node)
	benchmark.ReportAllocs()
	for benchmark.Loop() {
		for instance := range moved {
			node.Instances.MarkChanged(instance * spacing)
		}
		first.instancedDetailFor(node)
		second.instancedDetailFor(node)
	}
}

// A simulation that moves all its instances every frame (a flock, traffic) marks them Dirty, as
// the tutorial's table says to when most of them moved. The planner then builds the node's grid
// anew: buildInstanceGrid, a new instancedDetail, nonEmptyCells, levelEditsOf and the selections'
// fill: 22 allocations a frame for a forest of a thousand with shadows (15 through gles' Draw),
// where every other steady frame allocates nothing. Rebuilding the grid into what the old one
// held would cost none.
func TestAForestMarkedDirtyEveryFrameAllocatesNothing(test *testing.T) {
	test.Skip("hunter: instances marked Dirty every frame cost 22 allocations a frame (round 334)")
	instances := forest(1000)
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: cubeWithASimplerVersion(), Instances: instances}}
	camera := viewpoint.Lens{Position: graphics.Vector{50, 30, 120, 1}, Target: graphics.Vector{50, 0, 50, 1},
		Up: graphics.Vector{0, 1, 0, 0}, Near: 0.5, Far: 2000}
	planner := NewPlanner(MergingStore{})
	step := 0
	frame := func() {
		for index := range instances.Transforms {
			instances.Transforms[index][13] = float32(step%10) * 0.01 // every instance rises and falls
		}
		instances.Dirty = true
		step++
		planned := planner.Plan(world, camera, benchmarkWidth, benchmarkHeight, DefaultShadowSettings())
		for _, command := range planned.Commands {
			planner.InstanceBatches(command, planned.View, MainPass)
			planner.InstanceBatches(command, planned.Shadow.View, ShadowPass)
		}
	}
	for range 100 {
		frame()
	}
	if allocations := testing.AllocsPerRun(50, frame); allocations != 0 {
		test.Errorf("a frame with its instances marked Dirty allocated %v times", allocations)
	}
}
