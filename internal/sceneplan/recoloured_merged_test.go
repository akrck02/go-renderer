package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// A mesh recoloured in place (a field turning from green to gold) keeps its box: the instances
// stand where they stood, but the merged copies gles draws must take the new colours, as they take
// new positions (TestMergedCopiesFollowTheMeshTheyCopyWhenItChanges).
func TestMergedCopiesFollowAMeshRecolouredInPlace(test *testing.T) {
	test.Skip("hunter: merged copies are made again only when the mesh's box changes, so a mesh marked Dirty with new colours keeps its copies' old ones; the same cause as opengl's TestAnInstancedMeshEditedInPlaceIsDrawnEdited (severity 2, pre-existing)")
	mesh := cube(2)
	mesh.Colors = make([]float32, 4*mesh.VertexCount())
	for index := range mesh.Colors {
		mesh.Colors[index] = 1 // white
	}
	node := &scene.Node{Mesh: mesh, Instances: &scene.Instances{Transforms: inFront(2)}}
	world := scene.New()
	world.Nodes = []*scene.Node{node}
	planner := NewPlanner(MergingStore{})
	if len(mergedCopies(planner, world, node)) == 0 {
		test.Fatal("no merged copies were drawn")
	}
	for vertex := range mesh.VertexCount() {
		mesh.Colors[4*vertex+1], mesh.Colors[4*vertex+2] = 0, 0 // white to red
	}
	mesh.Dirty = true
	merged := mergedCopies(planner, world, node)
	if len(merged) == 0 {
		test.Fatal("no merged copies were drawn after the edit")
	}
	if green := merged[0].Colors[1]; green != 0 {
		test.Errorf("the first copy's first vertex keeps green %v, want the recoloured mesh's 0", green)
	}
}
