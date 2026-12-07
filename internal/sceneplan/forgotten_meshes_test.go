package sceneplan

import (
	"runtime"
	"testing"
	"weak"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// A program that makes its scene again (a plan whose rooms change colour) leaves its old meshes
// behind; the Nintendo 3DS renderer lets go of them after a second (nextFrame), and so must the
// planner, or their vertices stay in memory for as long as the program runs.
func TestAMeshNoLongerInTheSceneIsLetGo(test *testing.T) {
	planner := NewPlanner(MergingStore{})
	world := scene.New()
	old := litTriangle()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: old}}
	planAndDraw(planner, world)
	forgotten := weak.Make(old)
	old = nil
	const framesLater = 600 // ten seconds at 60 frames a second
	for range framesLater {
		world.Nodes[0].Mesh = litTriangle()
		planAndDraw(planner, world)
	}
	runtime.GC()
	if forgotten.Value() != nil {
		test.Fatal("the planner still holds a mesh left out of the scene ten seconds ago")
	}
	runtime.KeepAlive(planner) // the planner goes on drawing frames
}

// Instances left out of the scene are let go the same way: their grid and batches go with them.
func TestInstancesNoLongerInTheSceneAreLetGo(test *testing.T) {
	planner := NewPlanner(MergingStore{})
	world := scene.New()
	old := inFrontOfTheCamera()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: litTriangle(), Instances: old}}
	planAndDraw(planner, world)
	forgotten := weak.Make(old)
	old = nil
	const framesLater = 600 // ten seconds at 60 frames a second
	for range framesLater {
		world.Nodes[0].Instances = inFrontOfTheCamera()
		planAndDraw(planner, world)
	}
	runtime.GC()
	if forgotten.Value() != nil {
		test.Fatal("the planner still holds instances left out of the scene ten seconds ago")
	}
	runtime.KeepAlive(planner)
}

// inFrontOfTheCamera makes one instance where lookingDownMinusZ sees it.
func inFrontOfTheCamera() *scene.Instances {
	return &scene.Instances{Transforms: []graphics.Matrix{graphics.Translate(graphics.Vector{0, 0, -10, 0})}}
}

// planAndDraw plans a frame and asks for each mesh to draw, as a backend does.
func planAndDraw(planner *Planner, world *scene.Scene) {
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	for _, command := range frame.Commands {
		if command.Node.Instances != nil {
			planner.InstanceBatches(command, frame.View, MainPass)
			continue
		}
		planner.MeshToDraw(command, frame.View)
	}
}

// A program that moves to a smaller scene (another level, a closed document) must not keep the
// larger one's meshes, and their textures, alive through the planner.
func TestTheMeshesOfALargerSceneLeftBehindAreLetGo(test *testing.T) {
	planner := NewPlanner(MergingStore{})
	larger := scene.New()
	larger.Environment.Water = &scene.Water{Size: 100}
	var left []weak.Pointer[scene.Mesh]
	const meshes = 10
	for range meshes {
		mesh := litTriangle()
		left = append(left, weak.Make(mesh))
		larger.Nodes = append(larger.Nodes, &scene.Node{Transform: graphics.Identity(), Mesh: mesh})
	}
	planAndDraw(planner, larger)
	larger = nil
	smaller := scene.New()
	smaller.Environment.Water = &scene.Water{Size: 100}
	smaller.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: litTriangle()}}
	const framesLater = 300 // five seconds at 60 frames a second
	for range framesLater {
		planAndDraw(planner, smaller)
	}
	runtime.GC()
	for index, pointer := range left {
		if pointer.Value() != nil {
			test.Fatalf("mesh %d of the scene left five seconds ago is still held", index)
		}
	}
	runtime.KeepAlive(planner)
}

// A group of instances that leaves the frame long enough to be swept (the camera turned away for
// a couple of seconds) and comes back must not cost the backend new buffers each time: a store
// that cannot free a batch (not a BatchForgetter) would have them stay on the GPU for good.
func TestAGroupBackAfterASweepGetsNoNewBuffersTheOldOnesAreLost(test *testing.T) {
	instances := inFrontOfTheCamera()
	node := &scene.Node{Transform: graphics.Identity(), Mesh: cube(2), Instances: instances}
	world := scene.New()
	store := &handleStore{}
	planner := NewPlanner(store)
	const returns = 5
	const framesAway = 3 * framesBetweenSweeps
	for range returns {
		world.Nodes = []*scene.Node{node}
		planAndDraw(planner, world)
		world.Nodes = nil
		for range framesAway {
			planAndDraw(planner, world)
		}
	}
	if store.made != 1 {
		test.Fatalf("a group shown %d times made %d batch handles and none were freed; want 1 reused", returns, store.made)
	}
}

// A mesh drawn every other frame is asked for in every generation, so it is never measured again.
func TestAMeshDrawnEveryOtherFrameKeepsItsBox(test *testing.T) {
	mesh := litTriangle()
	world := scene.New()
	planner := NewPlanner(MergingStore{})
	node := &scene.Node{Transform: graphics.Identity(), Mesh: mesh}
	for frame := range 4 * framesBetweenSweeps {
		world.Nodes = nil
		if frame%2 == 0 {
			world.Nodes = []*scene.Node{node}
		}
		planAndDraw(planner, world)
		if _, found := planner.meshBoxes.boxes[mesh]; frame > 0 && !found {
			test.Fatalf("frame %d: the box of a mesh drawn every other frame was forgotten", frame)
		}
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
// the backends that merge instances (OpenGL ES 2, the 3DS), the handle is a MergedBatch.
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

// Leaving a scene with water for one without (a harbour, then a desert) must let the first go too:
// with no water the seabed is not planned, so nothing refills or clears what it kept.
func TestAWateredSceneLeftForADryOneIsLetGo(test *testing.T) {
	planner := NewPlanner(MergingStore{})
	watered := scene.New()
	watered.Environment.Water = &scene.Water{Size: 100}
	mesh := litTriangle()
	watered.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: mesh}}
	planAndDraw(planner, watered)
	forgotten := weak.Make(mesh)
	mesh, watered = nil, nil
	dry := scene.New()
	dry.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: litTriangle()}}
	for range 3 * framesBetweenSweeps {
		planAndDraw(planner, dry)
	}
	runtime.GC()
	if forgotten.Value() != nil {
		test.Fatal("the mesh of the watered scene left behind is still held")
	}
	runtime.KeepAlive(planner)
}

// Back at the watered scene after a dry one, the seabed is fitted and drawn again: what it forgot
// must not make it think the map it drew before is still there.
func TestBackAtAWateredSceneTheSeabedIsDrawnAgain(test *testing.T) {
	planner := NewPlanner(MergingStore{})
	watered := scene.New()
	watered.Environment.Water = &scene.Water{Size: 100}
	watered.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: litTriangle()}}
	dry := scene.New()
	dry.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: litTriangle()}}
	plan := func(world *scene.Scene) SeabedPlan {
		return planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{}).Seabed
	}
	first := plan(watered)
	if !first.Redraw || !first.Available {
		test.Fatalf("the first watered frame: %+v", first)
	}
	if again := plan(watered); again.Redraw || !again.Available {
		test.Fatalf("the same watered scene again: %+v", again)
	}
	if dried := plan(dry); dried.Available || dried.Redraw {
		test.Fatalf("a dry scene has a seabed: %+v", dried)
	}
	back := plan(watered)
	if !back.Redraw || !back.Available || back.Region != first.Region || len(back.Casters) != 1 {
		test.Fatalf("back at the watered scene: %+v; want it drawn again over %+v", back, first.Region)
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
