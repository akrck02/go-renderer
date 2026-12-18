package sceneplan

import (
	"runtime"
	"testing"
	"weak"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
	"github.com/akrck02/go-renderer/viewpoint"
)

// BenchmarkPlanningTheFirstFrame measures what a scene costs the planner when it is first shown,
// just loaded: measuring its meshes and filling its batches, before any frame can reuse them.
func BenchmarkPlanningTheFirstFrame(benchmark *testing.B) {
	lens := viewpoint.Lens{Position: graphics.Vector{0, 60, 220, 1}, Target: graphics.Vector{0, 0, 0, 1},
		Up: graphics.Vector{0, 1, 0, 0}, Near: 0.5, Far: 2000}
	benchmark.ReportAllocs()
	for benchmark.Loop() {
		benchmark.StopTimer()
		world := sample.Island()
		benchmark.StartTimer()
		NewPlanner(MergingStore{}).Plan(world, lens, benchmarkWidth, benchmarkHeight, DefaultShadowSettings())
	}
}

// The framebuffer the benchmark plans for, in pixels.
const benchmarkWidth, benchmarkHeight = 1280, 720

// BenchmarkPlanningAFrameOfTheSampleIsland measures what a frame of the sample island costs the
// planner, with shadows, once its first frame has measured the scene and filled the batches.
func BenchmarkPlanningAFrameOfTheSampleIsland(benchmark *testing.B) {
	measurePlanning(benchmark, sample.Island())
}

// BenchmarkPlanningAFrameOfTheSampleIslandWithoutTextures measures the same frame with every
// surface in its plain colour: what planning a scene without textures costs.
func BenchmarkPlanningAFrameOfTheSampleIslandWithoutTextures(benchmark *testing.B) {
	world := sample.Island()
	world.Walk(func(node *scene.Node, _ graphics.Matrix) {
		if node.Mesh != nil && node.Mesh.Material != nil {
			node.Mesh.Material.Texture = nil
		}
	})
	measurePlanning(benchmark, world)
}

func measurePlanning(benchmark *testing.B, world *scene.Scene) {
	camera := viewpoint.Lens{Position: graphics.Vector{0, 60, 220, 1}, Target: graphics.Vector{0, 0, 0, 1},
		Up: graphics.Vector{0, 1, 0, 0}, Near: 0.5, Far: 2000}
	planner := NewPlanner(MergingStore{})
	planner.Plan(world, camera, benchmarkWidth, benchmarkHeight, DefaultShadowSettings())
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for range benchmark.N {
		planner.Plan(world, camera, benchmarkWidth, benchmarkHeight, DefaultShadowSettings())
	}
}

func TestPlanningAFrameAfterTheFirstAllocatesNothing(test *testing.T) {
	world := sample.Island()
	camera := viewpoint.Lens{Position: graphics.Vector{0, 60, 220, 1}, Target: graphics.Vector{0, 0, 0, 1},
		Up: graphics.Vector{0, 1, 0, 0}, Near: 0.5, Far: 2000}
	planner := NewPlanner(MergingStore{})
	planner.Plan(world, camera, benchmarkWidth, benchmarkHeight, DefaultShadowSettings())
	allocations := framesAllocations(func() {
		planner.Plan(world, camera, benchmarkWidth, benchmarkHeight, DefaultShadowSettings())
	})
	if allocations != 0 {
		test.Fatalf("%d frames allocate %v times", framesCounted, allocations)
	}
}

// framesCounted are the frames counted together in one run: AllocsPerRun divides what it counts
// by its runs, rounding down, so one frame a run would hide an allocation made every few frames.
const framesCounted = 100

// framesAllocations counts what framesCounted frames allocate, all of them together.
func framesAllocations(frame func()) float64 {
	return testing.AllocsPerRun(1, func() {
		for range framesCounted {
			frame()
		}
	})
}

// BenchmarkPlanningAFrameWhereACasterMoves measures the island with nothing marked as ground, so
// every opaque lit mesh casts into the ground depth map, and one of them (the house, standing for a
// boat) moving every frame: the planner fits the map again each time.
func BenchmarkPlanningAFrameWhereACasterMoves(benchmark *testing.B) {
	world, house := islandWithoutGround()
	camera := viewpoint.Lens{Position: graphics.Vector{0, 60, 220, 1}, Target: graphics.Vector{0, 0, 0, 1},
		Up: graphics.Vector{0, 1, 0, 0}, Near: 0.5, Far: 2000}
	planner := NewPlanner(MergingStore{})
	planner.Plan(world, camera, benchmarkWidth, benchmarkHeight, DefaultShadowSettings())
	benchmark.ReportAllocs()
	for frame := 0; benchmark.Loop(); frame++ {
		house.Transform[12] += float32(frame%2*2 - 1) // a step aside and back
		planner.Plan(world, camera, benchmarkWidth, benchmarkHeight, DefaultShadowSettings())
	}
}

// BenchmarkPlanningAFrameWhereNoCasterMoves is the same island, still: the map is kept.
func BenchmarkPlanningAFrameWhereNoCasterMoves(benchmark *testing.B) {
	world, _ := islandWithoutGround()
	measurePlanning(benchmark, world)
}

// islandWithoutGround is the sample island with no mesh marked as ground, and its house.
func islandWithoutGround() (*scene.Scene, *scene.Node) {
	world := sample.Island()
	var house *scene.Node
	world.Walk(func(node *scene.Node, _ graphics.Matrix) {
		if node.Mesh != nil {
			node.Mesh.Ground = false
		}
		if node.Name == "house" {
			house = node
		}
	})
	return world, house
}

// BenchmarkPlanningAFrameWhereACasterComesAndGoes measures the island with nothing marked as
// ground and a small caster ahead of all the others, its forest among them, hidden and shown
// again in turn every frame: one caster leaves the ground depth map's list, or comes back to it.
func BenchmarkPlanningAFrameWhereACasterComesAndGoes(benchmark *testing.B) {
	world, _ := islandWithoutGround()
	comer := &scene.Node{Transform: graphics.Translate(graphics.Vector{10, 0, 10, 0}), Mesh: litTriangle()}
	world.Nodes = append([]*scene.Node{comer}, world.Nodes...)
	camera := viewpoint.Lens{Position: graphics.Vector{0, 60, 220, 1}, Target: graphics.Vector{0, 0, 0, 1},
		Up: graphics.Vector{0, 1, 0, 0}, Near: 0.5, Far: 2000}
	planner := NewPlanner(MergingStore{})
	planner.Plan(world, camera, benchmarkWidth, benchmarkHeight, DefaultShadowSettings())
	benchmark.ReportAllocs()
	for benchmark.Loop() {
		comer.Hidden = !comer.Hidden
		planner.Plan(world, camera, benchmarkWidth, benchmarkHeight, DefaultShadowSettings())
	}
}

// A program that makes its scene again (a plan whose rooms change colour) leaves its old meshes and
// instances behind; the Nintendo 3DS renderer lets go of them after a second (nextFrame), and so
// must the planner, with the grids and batches it made for them, or they stay in memory for as long
// as the program runs.
func TestMeshesAndInstancesNoLongerInTheSceneAreLetGo(test *testing.T) {
	for name, replace := range map[string]func(node *scene.Node) (gone func() bool){
		"a mesh": func(node *scene.Node) func() bool {
			old := weak.Make(node.Mesh)
			node.Mesh, node.Instances = litTriangle(), nil // a single mesh, not instanced
			return func() bool { return old.Value() == nil }
		},
		"instances": func(node *scene.Node) func() bool {
			old := weak.Make(node.Instances)
			node.Instances = inFrontOfTheCamera()
			return func() bool { return old.Value() == nil }
		},
	} {
		planner := NewPlanner(MergingStore{})
		world := scene.New()
		world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: litTriangle(), Instances: inFrontOfTheCamera()}}
		planAndDraw(planner, world)
		gone := replace(world.Nodes[0])
		const framesLater = 600 // ten seconds at 60 frames a second
		for range framesLater {
			replace(world.Nodes[0])
			planAndDraw(planner, world)
		}
		runtime.GC()
		if !gone() {
			test.Errorf("the planner still holds %s left out of the scene ten seconds ago", name)
		}
		runtime.KeepAlive(planner) // the planner goes on drawing frames
	}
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
	larger.Nodes = append(larger.Nodes, depthReader())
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
	smaller.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: litTriangle()}, depthReader()}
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
