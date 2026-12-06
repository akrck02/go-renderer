package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 71: the merged copies that OpenGL ES 2 draws, after the mesh they copy changes.

// mergedCopies plans a frame and returns the meshes the node's batches are merged into, as gles
// draws them.
func mergedCopies(planner *Planner, world *scene.Scene, node *scene.Node) []*scene.Mesh {
	var merged []*scene.Mesh
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	for _, command := range frame.Commands {
		if command.Node != node {
			continue
		}
		for _, batch := range planner.InstanceBatches(command, frame.View, MainPass) {
			if batch.Count > 0 {
				merged = append(merged, batch.Handle.(*MergedBatch).MergedFor(batch.Mesh, batch.Count)...)
			}
		}
	}
	return merged
}

// A program that edits the mesh its instances copy (a tree that grows, its vertices moved) marks
// it Dirty, and every copy must follow, as they do where instances are drawn by the GPU, even when
// another renderer took the mark first (ClearDirty) and only the version tells.
func TestMergedCopiesFollowTheMeshTheyCopyWhenItChanges(test *testing.T) {
	mesh := cube(2)
	node := &scene.Node{Mesh: mesh, Instances: &scene.Instances{Transforms: inFront(2)}}
	world := scene.New()
	world.Nodes = []*scene.Node{node}
	planner := NewPlanner(MergingStore{})
	if len(mergedCopies(planner, world, node)) == 0 {
		test.Fatal("no merged copies were drawn")
	}
	for index := range mesh.Positions {
		mesh.Positions[index] *= 2 // the tree grows to twice its size
	}
	mesh.Dirty = true
	mesh.ClearDirty()
	merged := mergedCopies(planner, world, node)
	if len(merged) == 0 {
		test.Fatal("no merged copies were drawn after the edit")
	}
	first := merged[0].Positions[0] - node.Instances.Transforms[0][12]
	if want := mesh.Positions[0]; first != want {
		test.Errorf("the first copy's first vertex is at x = %v from its place, want the grown mesh's %v", first, want)
	}
}
