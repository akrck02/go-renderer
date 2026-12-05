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
	test.Skip("hunter: the first planner to meet Instances.Changed clears it, so a second renderer's planner keeps the instance where it was (severity 2)")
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
	test.Skip("hunter: a backend clears Mesh.Dirty when it uploads, so a second renderer's planner keeps the mesh's old box (severity 2)")
	mesh := &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2}}
	first, second := NewPlanner(MergingStore{}), NewPlanner(MergingStore{})
	first.meshBoxes.of(mesh)
	second.meshBoxes.of(mesh)
	mesh.Positions[3], mesh.Dirty = 300, true // the program stretches the mesh
	first.meshBoxes.of(mesh)                  // the first renderer plans
	mesh.Dirty = false                        // and uploads it, as every backend does
	if grown := second.meshBoxes.of(mesh); grown.maximum[0] != 300 {
		test.Errorf("the second planner's box reaches x = %v, want 300", grown.maximum[0])
	}
}
