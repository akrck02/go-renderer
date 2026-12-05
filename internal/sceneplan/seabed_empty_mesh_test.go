package sceneplan

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// A program may add a mesh before filling it (a simulation's ground, grown later); the seabed map
// must still be fitted to the ground that is there.
func TestAnEmptyMeshLeavesTheSeabedRegionFinite(test *testing.T) {
	test.Skip("hunter: regression of dfa0d7b: a lit mesh with no vertices merges its empty box (+Inf to -Inf) through the matrix, Inf times 0 gives NaN, and the whole seabed region becomes NaN; scene.Bounds used to skip it (severity 2)")
	empty := &scene.Mesh{Material: &scene.Material{Kind: scene.LitKind, BaseColor: graphics.Vector{1, 1, 1, 1}}}
	world := scene.New()
	world.Environment.Water = &scene.Water{Size: 100}
	world.Nodes = []*scene.Node{
		{Transform: graphics.Identity(), Mesh: litTriangle()},
		{Transform: graphics.Translate(graphics.Vector{10, 0, 0, 0}), Mesh: empty},
	}
	plan := NewPlanner(MergingStore{}).Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{}).Seabed
	for _, value := range append(plan.Region.ViewProjection[:], plan.Region.Top, plan.Region.Bottom) {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			test.Fatalf("got %+v, want a finite seabed region", plan.Region)
		}
	}
}
