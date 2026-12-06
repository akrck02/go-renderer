package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 49: a scene drawn by two renderers, each with its own planner. The scene's change
// marks (Mesh.Dirty, Instances.Dirty and Changed) are cleared by whichever renderer meets them
// first, and the other plans on what it remembered.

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

// A mesh changed and marked Dirty is measured again by both renderers' planners: the first
// renderer uploads it and clears the mark before the second plans, which must not cull it with the
// box it had.
func TestAMeshMarkedDirtyIsMeasuredAgainByBothRenderersPlans(test *testing.T) {
	mesh := &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2}}
	first, second := NewPlanner(MergingStore{}), NewPlanner(MergingStore{})
	first.meshBoxes.of(mesh)
	second.meshBoxes.of(mesh)
	mesh.Positions[3], mesh.Dirty = 300, true // the program stretches the mesh
	first.meshBoxes.of(mesh)                  // the first renderer plans
	mesh.ClearDirty()                         // and uploads it, as gles, opengl and the 3DS do
	if grown := second.meshBoxes.of(mesh); grown.maximum[0] != 300 {
		test.Errorf("the second planner's box reaches x = %v, want 300", grown.maximum[0])
	}
}

// A ground tile moved under water is redrawn into both renderers' seabed maps: the first renderer
// taking the instances' mark must not leave the second one's map as it was.
func TestAMovedGroundTileRedrawsBothRenderersSeabeds(test *testing.T) {
	world, node := instancedGroundOverWater()
	first, second := NewPlanner(MergingStore{}), NewPlanner(MergingStore{})
	planAndDrawMainPass(first, world, node)
	planAndDrawMainPass(second, world, node)
	node.Instances.Transforms[1] = graphics.Translate(graphics.Vector{40, 0, -10, 0})
	node.Instances.MarkChanged(1)
	for index, planner := range []*Planner{first, second} {
		if plan := planAndDrawMainPass(planner, world, node); !plan.Redraw {
			test.Errorf("planner %d of 2 keeps its seabed map as it was", index+1)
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
