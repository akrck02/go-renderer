package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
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
