package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// A mesh's simpler versions (Details) are meshes of their own, and a program recolouring a field
// recolours them too, marking each Dirty. gles draws a far field only through the merged copies of
// the simpler version, which nothing else uploads, so those copies must take its new colours as
// the finest mesh's copies do (TestMergedCopiesFollowAMeshRecolouredInPlace).
func TestMergedCopiesFollowASimplerVersionRecolouredInPlace(test *testing.T) {
	test.Skip("hunter: instancedDetailFor watches only the finest mesh's edit (editOf(node.Mesh)), never its Details' meshes, so a simpler version recoloured and marked Dirty keeps its merged copies' old colours in gles, even once its version moved (severity 2, pre-existing)")
	simpler := cube(2)
	paintMesh(simpler, 0, 1, 0) // green
	mesh := cube(2)
	mesh.Details = []scene.DetailLevel{{Mesh: simpler, ScreenSize: 1000}} // drawn at any distance
	node := &scene.Node{Mesh: mesh, Instances: &scene.Instances{Transforms: inFront(2)}}
	world := scene.New()
	world.Nodes = []*scene.Node{node}
	planner := NewPlanner(MergingStore{})
	merged := mergedCopies(planner, world, node)
	if len(merged) == 0 || len(merged[0].Colors) == 0 {
		test.Fatal("the simpler version's merged copies were not drawn")
	}
	paintMesh(simpler, 1, 0, 0) // red
	simpler.Dirty = true
	merged = mergedCopies(planner, world, node)
	if len(merged) == 0 {
		test.Fatal("no merged copies were drawn after the edit")
	}
	if green := merged[0].Colors[1]; green != 0 {
		test.Errorf("the first copy's first vertex keeps green %v, want the recoloured simpler version's 0", green)
	}
}
