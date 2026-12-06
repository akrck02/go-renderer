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

// A simpler version swapped for another mesh, new and never edited, is a change though no mesh
// was marked: its merged copies are the new mesh's, not the old one's at the same version.
func TestMergedCopiesFollowASimplerVersionSwappedForAnother(test *testing.T) {
	green, red := cube(2), cube(2)
	paintMesh(green, 0, 1, 0)
	paintMesh(red, 1, 0, 0)
	mesh := cube(2)
	mesh.Details = []scene.DetailLevel{{Mesh: green, ScreenSize: 1000}} // drawn at any distance
	node := &scene.Node{Mesh: mesh, Instances: &scene.Instances{Transforms: inFront(2)}}
	world := scene.New()
	world.Nodes = []*scene.Node{node}
	planner := NewPlanner(MergingStore{})
	if merged := mergedCopies(planner, world, node); len(merged) == 0 || len(merged[0].Colors) == 0 {
		test.Fatal("the simpler version's merged copies were not drawn")
	}
	mesh.Details[0].Mesh = red
	merged := mergedCopies(planner, world, node)
	if len(merged) == 0 || merged[0].Colors[1] != 0 {
		test.Errorf("after the swap the copies are %v, want the red mesh's", merged)
	}
}
