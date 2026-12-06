package loaders

import (
	"bytes"
	"os"
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 85: lesson 6's island through every way a program opens it.

// The island read from embedded bytes (ReadScene, lesson 6's embed program) brings what the file
// opened by its path does: the label, the sea, the walkable ground and the lamp.
func TestTheTutorialsIslandReadFromBytesIsTheIslandLoadedFromItsPath(test *testing.T) {
	islandFile, err := os.ReadFile(tutorialIslandPath)
	if err != nil {
		test.Fatal(err)
	}
	loaded, err := LoadScene(tutorialIslandPath)
	if err != nil {
		test.Fatal(err)
	}
	read, err := ReadScene(bytes.NewReader(islandFile))
	if err != nil {
		test.Fatal(err)
	}
	if len(read.Overlay.Labels) != len(loaded.Overlay.Labels) || read.Overlay.Labels[0].Text != loaded.Overlay.Labels[0].Text {
		test.Errorf("read from bytes the labels are %+v; from the path %+v", read.Overlay.Labels, loaded.Overlay.Labels)
	}
	if read.Environment.Water == nil || *read.Environment.Water != *loaded.Environment.Water {
		test.Errorf("read from bytes the sea is %+v; from the path %+v", read.Environment.Water, loaded.Environment.Water)
	}
	readHeight, readOnGround := read.GroundHeight(0, 0)
	loadedHeight, loadedOnGround := loaded.GroundHeight(0, 0)
	if readHeight != loadedHeight || readOnGround != loadedOnGround {
		test.Errorf("read from bytes the ground is %v (%v); from the path %v (%v)", readHeight, readOnGround, loadedHeight, loadedOnGround)
	}
	if findIslandNode(read.Nodes, "lamp") == nil {
		test.Error("read from bytes the island has no lamp")
	}
}

// LoadModel, the immediate renderers' loader, opens the island too, with a mesh for each of the
// scene's meshes.
func TestTheTutorialsIslandOpensAsAModel(test *testing.T) {
	model, err := LoadModel(tutorialIslandPath)
	if err != nil {
		test.Fatal(err)
	}
	world, err := LoadScene(tutorialIslandPath)
	if err != nil {
		test.Fatal(err)
	}
	meshes := countMeshes(world.Nodes)
	if len(model.Meshes) != meshes {
		test.Errorf("the model has %d meshes; the scene %d", len(model.Meshes), meshes)
	}
}

// countMeshes counts the nodes with a mesh, children included.
func countMeshes(nodes []*scene.Node) int {
	meshes := 0
	for _, node := range nodes {
		if node.Mesh != nil {
			meshes++
		}
		meshes += countMeshes(node.Children)
	}
	return meshes
}
