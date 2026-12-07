package sceneplan

import (
	"fmt"
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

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

// paintMesh gives every vertex of a mesh the same colour.
func paintMesh(mesh *scene.Mesh, red, green, blue float32) {
	mesh.Colors = make([]float32, 4*mesh.VertexCount())
	for vertex := range mesh.VertexCount() {
		copy(mesh.Colors[4*vertex:], []float32{red, green, blue, 1})
	}
}

// mergedCopyEdit is an edit a program makes to an instanced node's mesh, or to the simpler version
// drawn at every distance, marked as the docs ask, between two frames.
type mergedCopyEdit func(node *scene.Node)

// grow moves every vertex of the node's mesh twice as far out and marks it Dirty, and another
// renderer takes the mark (ClearDirty) before this planner sees it: only the version tells.
func grow(node *scene.Node) {
	for index := range node.Mesh.Positions {
		node.Mesh.Positions[index] *= 2
	}
	node.Mesh.Dirty = true
	node.Mesh.ClearDirty()
}

// repaint recolours the mesh drawn (the simpler version, when there is one) and marks it Dirty.
func repaint(red, green, blue float32) mergedCopyEdit {
	return func(node *scene.Node) {
		drawn := drawnVersion(node)
		paintMesh(drawn, red, green, blue)
		drawn.Dirty = true
	}
}

// drawnVersion is the mesh the node's copies are made of: its simpler version, when it has one.
func drawnVersion(node *scene.Node) *scene.Mesh {
	if len(node.Mesh.Details) > 0 {
		return node.Mesh.Details[0].Mesh
	}
	return node.Mesh
}

// The merged copies gles draws are the only way it draws an instanced mesh, and nothing else uploads
// the mesh or takes its mark: after every edit (a tree that grows, a field turning green to gold
// to red, a far field's simpler version recoloured or swapped for a new mesh never marked), the
// first copy's first vertex is the drawn version's, placed by its instance.
func TestMergedCopiesFollowEveryEditOfTheMeshTheyCopy(test *testing.T) {
	swap := func(node *scene.Node) {
		node.Mesh.Details[0].Mesh = cube(2)
		paintMesh(node.Mesh.Details[0].Mesh, 1, 0, 0)
	}
	cases := []struct {
		name    string
		simpler bool
		edits   []mergedCopyEdit
	}{
		{"grown, its mark taken by another renderer", false, []mergedCopyEdit{grow}},
		{"recoloured twice", false, []mergedCopyEdit{repaint(1, 0.8, 0), repaint(1, 0, 0)}},
		{"its simpler version recoloured", true, []mergedCopyEdit{repaint(1, 0, 0)}},
		{"its simpler version swapped for another", true, []mergedCopyEdit{swap}},
	}
	for _, each := range cases {
		node, world := editedNode(each.simpler)
		planner := NewPlanner(MergingStore{})
		mergedCopies(planner, world, node)
		for step, edit := range each.edits {
			edit(node)
			if problem := firstCopyDiffers(mergedCopies(planner, world, node), node); problem != "" {
				test.Errorf("%s, edit %d: %s", each.name, step+1, problem)
			}
		}
	}
}

// editedNode is a node of two green cubes in front of the camera, with a simpler version drawn at
// any distance when simpler is true.
func editedNode(simpler bool) (*scene.Node, *scene.Scene) {
	mesh := cube(2)
	paintMesh(mesh, 0, 1, 0)
	if simpler {
		version := cube(2)
		paintMesh(version, 0, 1, 0)
		mesh.Details = []scene.DetailLevel{{Mesh: version, ScreenSize: 1000}}
	}
	node := &scene.Node{Mesh: mesh, Instances: &scene.Instances{Transforms: inFront(2)}}
	world := scene.New()
	world.Nodes = []*scene.Node{node}
	return node, world
}

// firstCopyDiffers says how the first merged copy's first vertex differs from the drawn version's,
// placed by the first instance, or nothing when it does not.
func firstCopyDiffers(merged []*scene.Mesh, node *scene.Node) string {
	if len(merged) == 0 {
		return "no merged copies were drawn"
	}
	drawn := drawnVersion(node)
	if x := merged[0].Positions[0] - node.Instances.Transforms[0][12]; x != drawn.Positions[0] {
		return fmt.Sprintf("the first vertex is at x = %v from its place, want %v", x, drawn.Positions[0])
	}
	if colour := merged[0].Colors[0:4]; !slices.Equal(colour, drawn.Colors[0:4]) {
		return fmt.Sprintf("the first vertex is coloured %v, want %v", colour, drawn.Colors[0:4])
	}
	return ""
}
