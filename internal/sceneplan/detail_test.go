package sceneplan

import (
	"math"
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// countingStore is a BatchStore that keeps only how many instances each batch holds.
type countingStore struct{}

func (countingStore) FillBatch(_ any, _ *scene.Mesh, packed []float32) any {
	count := len(packed) / FloatsPerInstance
	return &count
}
func (countingStore) RewriteInstances(any, int, []float32) {}
func (countingStore) ForgetBatch(any)                      {}

// cube returns a cube of this side, centred on the origin, as twelve triangles over eight corners.
func cube(side float32) *scene.Mesh {
	half := side / 2
	mesh := &scene.Mesh{}
	for corner := range 8 {
		x, y, z := -half, -half, -half
		if corner&1 != 0 {
			x = half
		}
		if corner&2 != 0 {
			y = half
		}
		if corner&4 != 0 {
			z = half
		}
		mesh.Positions = append(mesh.Positions, x, y, z)
	}
	mesh.Indices = []uint32{0, 1, 3, 0, 3, 2, 4, 6, 7, 4, 7, 5, 0, 4, 5, 0, 5, 1, 2, 3, 7, 2, 7, 6, 0, 2, 6, 0, 6, 4, 1, 5, 7, 1, 7, 3}
	return mesh
}

// cubeWithASimplerVersion is a cube that is drawn as a simpler one below a tenth of the screen.
func cubeWithASimplerVersion() *scene.Mesh {
	mesh := cube(2)
	mesh.Details = []scene.DetailLevel{{Mesh: cube(2), ScreenSize: 0.1}}
	return mesh
}

// lookingDownMinusZ is a camera at the origin looking along -z.
var lookingDownMinusZ = viewpoint.Lens{Position: graphics.Vector{0, 0, 0, 1}, Target: graphics.Vector{0, 0, -1, 1},
	Up: graphics.Vector{0, 1, 0, 0}, Near: 0.5, Far: 5000}

func placedAt(mesh *scene.Mesh, x, y, z float32) *scene.Node {
	return &scene.Node{Mesh: mesh, Transform: graphics.Translate(graphics.Vector{x, y, z, 0})}
}

func TestASingleMeshIsCulledBehindTheCameraAndSimplerFarAway(test *testing.T) {
	near, far, behind := placedAt(cubeWithASimplerVersion(), 0, 0, -10), placedAt(cubeWithASimplerVersion(), 0, 0, -1000), placedAt(cubeWithASimplerVersion(), 0, 0, 50)
	world := scene.New()
	world.Nodes = []*scene.Node{near, far, behind}
	planner := NewPlanner(countingStore{})
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	drawn := map[*scene.Node]*scene.Mesh{}
	for _, command := range frame.Commands {
		if mesh, visible := planner.MeshToDraw(command, frame.View); visible {
			drawn[command.Node] = mesh
		}
	}
	if drawn[near] != near.Mesh {
		test.Errorf("the near cube is drawn as %p, not itself", drawn[near])
	}
	if drawn[far] != far.Mesh.Details[0].Mesh {
		test.Errorf("the far cube is drawn as %p, not its simpler version", drawn[far])
	}
	if _, visible := drawn[behind]; visible {
		test.Error("the cube behind the camera is drawn")
	}
}

// instancesDrawn plans a frame and counts the instances of a node drawn from the camera.
func instancesDrawn(planner *Planner, world *scene.Scene, node *scene.Node) int {
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	total := 0
	for _, command := range frame.Commands {
		if command.Node != node {
			continue
		}
		for _, batch := range planner.InstanceBatches(command, frame.View, MainPass) {
			if batch.Handle != nil {
				total += *batch.Handle.(*int)
			}
		}
	}
	return total
}

func TestInstancesAreDrawnOnlyWhereTheCameraSeesThem(test *testing.T) {
	inFront := &scene.Node{Mesh: cube(2), Instances: &scene.Instances{Transforms: []graphics.Matrix{
		graphics.Translate(graphics.Vector{0, 0, -10, 0}), graphics.Translate(graphics.Vector{1, 0, -12, 0}), graphics.Translate(graphics.Vector{-1, 0, -14, 0}),
	}}}
	behind := &scene.Node{Mesh: cube(2), Instances: &scene.Instances{Transforms: []graphics.Matrix{
		graphics.Translate(graphics.Vector{0, 0, 40, 0}), graphics.Translate(graphics.Vector{1, 0, 42, 0}),
	}}}
	world := scene.New()
	world.Nodes = []*scene.Node{inFront, behind}
	planner := NewPlanner(countingStore{})
	if count := instancesDrawn(planner, world, inFront); count != 3 {
		test.Errorf("%d of the three instances in front are drawn", count)
	}
	if count := instancesDrawn(planner, world, behind); count != 0 {
		test.Errorf("%d instances behind the camera are drawn", count)
	}
}

func TestAnInstancedMeshThatGrowsIntoViewIsDrawn(test *testing.T) {
	// a small cube far to the side, out of view; grown, it reaches across the view
	mesh := cube(2)
	node := &scene.Node{Mesh: mesh, Instances: &scene.Instances{Transforms: []graphics.Matrix{graphics.Translate(graphics.Vector{100, 0, -10, 0})}}}
	world := scene.New()
	world.Nodes = []*scene.Node{node}
	planner := NewPlanner(countingStore{})
	if count := instancesDrawn(planner, world, node); count != 0 {
		test.Fatalf("the small cube out of view is drawn %d times", count)
	}
	mesh.Positions = cube(400).Positions
	mesh.Dirty = true
	if count := instancesDrawn(planner, world, node); count != 1 {
		test.Fatalf("the grown cube in view is drawn %d times, wanted 1", count)
	}
}

// drawFromBothPasses plans a frame and chooses the node's batches for the camera and, when
// shadows is true, for the shadow map too, which uses the same view here.
func drawFromBothPasses(planner *Planner, world *scene.Scene, node *scene.Node, shadows bool) {
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	for _, command := range frame.Commands {
		if command.Node != node {
			continue
		}
		planner.InstanceBatches(command, frame.View, MainPass)
		if shadows {
			planner.InstanceBatches(command, frame.View, ShadowPass)
		}
	}
}

func inFront(count int) []graphics.Matrix {
	transforms := make([]graphics.Matrix, count)
	for index := range transforms {
		transforms[index] = graphics.Translate(graphics.Vector{float32(index), 0, -10, 0})
	}
	return transforms
}

func TestAChangedInstanceIsNotWrittenPastAStaleShadowBatch(test *testing.T) {
	instances := &scene.Instances{Transforms: inFront(1)}
	node := &scene.Node{Mesh: cube(2), Instances: instances}
	world := scene.New()
	world.Nodes = []*scene.Node{node}
	planner := NewPlanner(MergingStore{})
	drawFromBothPasses(planner, world, node, true) // shadows on: the shadow batch holds one instance
	instances.Transforms, instances.Dirty = inFront(3), true
	drawFromBothPasses(planner, world, node, false) // shadows off: the grid is built again for three
	instances.MarkChanged(2)
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Fatalf("rewriting the changed instance panicked: %v", recovered)
		}
	}()
	drawFromBothPasses(planner, world, node, false)
}

// A mesh whose simpler versions are taken away draws fewer levels: the batches of the levels gone
// are freed, not dropped with their buffers still on the GPU.
func TestTheBatchOfALevelTakenAwayIsFreed(test *testing.T) {
	mesh := cube(2)
	mesh.Details = []scene.DetailLevel{{Mesh: litTriangle(), ScreenSize: 0.5}}
	instances := inFrontOfTheCamera()
	instances.Transforms = append(instances.Transforms, graphics.Translate(graphics.Vector{0, 0, -200, 0}))
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: mesh, Instances: instances}}
	store := &handleStore{}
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

// Levels taken away free exactly their own batches, never one still drawn, and when the levels
// come back their batches start empty: a freed handle given to FillBatch again would make a
// backend write into buffers it already deleted.
func TestLevelsTakenAwayAndBackFreeOnlyTheirOwnBatches(test *testing.T) {
	store := &handleStore{}
	kept, first, second := 0, 1, 2
	batches := []Batch{{Handle: &kept}, {Handle: &first}, {Handle: &second}}
	batches = resizeBatches(store, batches, 1)
	if len(store.forgotten) != 2 || !store.forgotten[&first] || !store.forgotten[&second] || batches[0].Handle != &kept {
		test.Fatalf("taking three levels down to one freed %v and kept %v, want the last two freed and the first kept",
			store.forgotten, batches[0].Handle)
	}
	batches = resizeBatches(store, batches, 3)
	if batches[0].Handle != &kept || batches[1].Handle != nil || batches[2].Handle != nil {
		test.Fatalf("the levels back hold %v, want the first kept and the others empty", batches)
	}
}

// turningInAForest is a frame of a camera standing in a wide forest and turning a little each
// frame, so the cells it sees, and the instances of its batches, change at every frame. Each call
// plans the frame and asks every command's meshes and batches for the main and shadow passes, as a
// backend does.
func turningInAForest() func() {
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: cubeWithASimplerVersion(), Instances: forest(20000)}}
	camera := viewpoint.Lens{Position: graphics.Vector{50, 3, 50, 1}, Up: graphics.Vector{0, 1, 0, 0}, Near: 0.5, Far: 2000}
	planner := NewPlanner(MergingStore{})
	angle := 0.0
	return func() {
		angle += 0.05
		camera.Target = graphics.Vector{50 + 10*float32(math.Cos(angle)), 2, 50 + 10*float32(math.Sin(angle)), 1}
		frame := planner.Plan(world, camera, benchmarkWidth, benchmarkHeight, DefaultShadowSettings())
		for _, command := range frame.Commands {
			planner.InstanceBatches(command, frame.View, MainPass)
			planner.InstanceBatches(command, frame.Shadow.View, ShadowPass)
		}
	}
}

// A camera that moves every frame changes which cells it sees, and the batches are filled again:
// a game's every frame. Filling them must make nothing new once the first frames have grown what
// they keep.
func TestAFrameWhoseCameraTurnsInAForestAllocatesNothing(test *testing.T) {
	frame := turningInAForest()
	for range 100 {
		frame()
	}
	if allocations := framesAllocations(frame); allocations != 0 {
		test.Fatalf("%d frames of a turning camera allocate %v times", framesCounted, allocations)
	}
}

func BenchmarkPlanningAFrameWhileTurningInAForest(benchmark *testing.B) {
	frame := turningInAForest()
	for range 100 {
		frame()
	}
	benchmark.ReportAllocs()
	for benchmark.Loop() {
		frame()
	}
}

// inPlaceStore keeps each batch's instances in one buffer it fills again in place, as Metal's
// store does: a GPU that reads the buffers once the frame is encoded draws, for every batch
// handed out in the frame, what its buffer holds at the end.
type inPlaceStore struct{}

func (inPlaceStore) FillBatch(handle any, _ *scene.Mesh, packed []float32) any {
	buffer, _ := handle.(*[]float32)
	if buffer == nil {
		buffer = new([]float32)
	}
	*buffer = append((*buffer)[:0], packed...)
	return buffer
}

func (inPlaceStore) RewriteInstances(handle any, position int, packed []float32) {
	copy((*handle.(*[]float32))[position*FloatsPerInstance:], packed)
}

func (inPlaceStore) ForgetBatch(any) {}

// Two nodes may draw the same instances with the same mesh in two places (one node walked under
// two parents, or two nodes given one Instances): each sees other cells. A batch handed out for
// one of them must not be filled again for the other in the same frame, or a GPU that reads the
// buffers after the frame is encoded draws the second one's instances twice (q284).
func TestABatchHandedOutInAFrameIsNotFilledAgainInIt(test *testing.T) {
	instances := &scene.Instances{} // two clumps 200 apart, enough for a cell each
	for index := range 4 * instancesPerCell {
		clump := float32(200 * (index % 2))
		instances.Transforms = append(instances.Transforms, graphics.Translate(graphics.Vector{clump, 0, -10, 0}))
	}
	mesh := cube(1)
	here := &scene.Node{Transform: graphics.Identity(), Mesh: mesh, Instances: instances}
	there := &scene.Node{Transform: graphics.Translate(graphics.Vector{-200, 0, 0, 0}), Mesh: mesh, Instances: instances}
	world := scene.New()
	world.Nodes = []*scene.Node{here, there}
	planner := NewPlanner(inPlaceStore{})
	for frame := range 3 {
		plan := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
		type handedOut struct {
			buffer *[]float32
			held   []float32
		}
		var drawn []handedOut
		for _, command := range plan.Commands {
			for _, batch := range planner.InstanceBatches(command, plan.View, MainPass) {
				if buffer, _ := batch.Handle.(*[]float32); buffer != nil && batch.Count > 0 {
					drawn = append(drawn, handedOut{buffer, append([]float32(nil), (*buffer)[:batch.Count*FloatsPerInstance]...)})
				}
			}
		}
		if len(drawn) != 2 {
			test.Fatalf("frame %d: %d batches drawn, want one for each node", frame, len(drawn))
		}
		for index, each := range drawn {
			if !slices.Equal((*each.buffer)[:len(each.held)], each.held) {
				test.Errorf("frame %d: batch %d was filled again after it was handed out", frame, index)
			}
		}
	}
}

// A frame takes the marks of every level of an instanced node's mesh when it asks for its
// batches, before a backend merges any of them (MergedFor): a mark left there would make the next
// frame see an edit that was drawn already.
func TestInstanceBatchesTakeTheMarksOfEveryLevel(test *testing.T) {
	mesh := cube(2)
	simpler := litTriangle()
	mesh.Details = []scene.DetailLevel{{Mesh: simpler, ScreenSize: 0.5}}
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: mesh, Instances: inFrontOfTheCamera()}}
	planner := NewPlanner(MergingStore{})
	for frame := range 3 {
		mesh.Dirty, simpler.Dirty = true, true
		planAndDraw(planner, world)
		if mesh.Dirty || simpler.Dirty {
			test.Fatalf("frame %d left the mesh Dirty %v and its simpler version Dirty %v", frame, mesh.Dirty, simpler.Dirty)
		}
	}
}
