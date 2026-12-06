package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// paintMesh gives every vertex of a mesh the same colour.
func paintMesh(mesh *scene.Mesh, red, green, blue float32) {
	mesh.Colors = make([]float32, 4*mesh.VertexCount())
	for vertex := range mesh.VertexCount() {
		copy(mesh.Colors[4*vertex:], []float32{red, green, blue, 1})
	}
}

// gles draws an instanced mesh only through its merged copies, so nothing uploads the mesh itself
// and nothing takes its Dirty mark (ClearDirty). A field recoloured twice (green, then gold, then
// red), marked Dirty after each edit as the docs ask, must show every edit, not only the first.
func TestMergedCopiesFollowAMeshRecolouredTwiceWithNoRendererTakingItsMark(test *testing.T) {
	test.Skip("hunter: gles draws an instanced mesh only through merged copies, so nothing calls ClearDirty on it; editOf then counts every later Dirty mark as the same edit and the copies keep the first recolouring's colours (severity 2, pre-existing: 237e389 fixes only the first edit)")
	mesh := cube(2)
	paintMesh(mesh, 0, 1, 0) // green
	node := &scene.Node{Mesh: mesh, Instances: &scene.Instances{Transforms: inFront(2)}}
	world := scene.New()
	world.Nodes = []*scene.Node{node}
	planner := NewPlanner(MergingStore{})
	if len(mergedCopies(planner, world, node)) == 0 {
		test.Fatal("no merged copies were drawn")
	}
	paintMesh(mesh, 1, 0.8, 0) // gold
	mesh.Dirty = true
	if merged := mergedCopies(planner, world, node); len(merged) == 0 || merged[0].Colors[0] != 1 {
		test.Fatal("the first recolouring did not reach the merged copies")
	}
	paintMesh(mesh, 1, 0, 0) // red
	mesh.Dirty = true
	merged := mergedCopies(planner, world, node)
	if len(merged) == 0 {
		test.Fatal("no merged copies were drawn after the second edit")
	}
	if green := merged[0].Colors[1]; green != 0 {
		test.Errorf("the first copy's first vertex keeps the gold's green %v, want the red mesh's 0", green)
	}
}
