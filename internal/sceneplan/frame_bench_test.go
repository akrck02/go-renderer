package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
	"github.com/akrck02/go-renderer/viewpoint"
)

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
	allocations := testing.AllocsPerRun(100, func() {
		planner.Plan(world, camera, benchmarkWidth, benchmarkHeight, DefaultShadowSettings())
	})
	if allocations != 0 {
		test.Fatalf("a frame allocates %v times", allocations)
	}
}

// BenchmarkPlanningAFrameWhereACasterMoves measures the island with nothing marked as ground, so
// every opaque lit mesh casts into the seabed map, and one of them (the house, standing for a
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
// again in turn every frame: one caster leaves the seabed map's list, or comes back to it.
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
