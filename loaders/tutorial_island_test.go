package loaders

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"flag"
	"math"
	"os"
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// tutorialIslandPath is the file lesson 6 of the tutorial opens: a small island made the way an
// exporter would, with the renderer's extras.
const tutorialIslandPath = "../docs/3-the-quest/island.glb"

var updateTutorialIsland = flag.Bool("update-island", false, "write lesson 6's island.glb again")

// islandHillSide is how many cells the island's hill has along each side; islandHillHeight is its
// height in the middle, in metres. They are lesson 1's hill, coarser, so the file stays small.
const (
	islandHillSide   = 24
	islandHillHeight = 4
)

// islandMesh is a mesh's positions and indices, before they are packed into the buffer.
type islandMesh struct {
	positions []float32
	indices   []uint16
}

// islandHill is lesson 1's round hill, side × side cells across 60 metres.
func islandHill() islandMesh {
	var hill islandMesh
	half, cell := float64(islandHillSide)/2, 60.0/islandHillSide
	for row := 0; row <= islandHillSide; row++ {
		for column := 0; column <= islandHillSide; column++ {
			x, z := (float64(column)-half)*cell, (float64(row)-half)*cell
			distance := math.Hypot(x, z) / 30
			y := islandHillHeight * math.Cos(math.Min(distance, 1.3)*math.Pi/2)
			hill.positions = append(hill.positions, float32(x), float32(y), float32(z))
		}
	}
	for row := range islandHillSide {
		for column := range islandHillSide {
			corner := uint16(row*(islandHillSide+1) + column)
			below := corner + islandHillSide + 1
			hill.indices = append(hill.indices, corner, below, corner+1, corner+1, below, below+1)
		}
	}
	return hill
}

// islandBox is lesson 1's box: standing on the origin, each face with vertices of its own.
func islandBox(width, height, depth float32) islandMesh {
	var box islandMesh
	x, z := width/2, depth/2
	corners := [8][3]float32{
		{-x, 0, -z}, {x, 0, -z}, {x, 0, z}, {-x, 0, z},
		{-x, height, -z}, {x, height, -z}, {x, height, z}, {-x, height, z},
	}
	faces := [6][4]int{{0, 1, 2, 3}, {7, 6, 5, 4}, {3, 2, 6, 7}, {1, 0, 4, 5}, {2, 1, 5, 6}, {0, 3, 7, 4}}
	for _, face := range faces {
		first := uint16(len(box.positions) / 3)
		for _, corner := range face {
			box.positions = append(box.positions, corners[corner][:]...)
		}
		box.indices = append(box.indices, first, first+1, first+2, first, first+2, first+3)
	}
	return box
}

// islandFile is lesson 6's island.glb: the hill (walkable, in grass), the tower with its label, its
// glowing lamp, and the sea and the wind in the scene's extras. The renderer works out the normals.
func islandFile(test *testing.T) []byte {
	test.Helper()
	var parts islandParts
	parts.add(test, islandHill(), 0)
	parts.add(test, islandBox(2, 8, 2), 1)
	parts.add(test, islandBox(3, 0.5, 0.5), 2)
	text, err := json.Marshal(islandDocument(&parts))
	if err != nil {
		test.Fatal(err)
	}
	return glbContainer(text, parts.buffer.Bytes())
}

// islandParts are the island's meshes as a glTF file holds them: their bytes in one buffer, and the
// views, accessors and meshes that point into it.
type islandParts struct {
	buffer                         bytes.Buffer
	bufferViews, accessors, meshes []any
}

// add writes a mesh's positions and indices into the buffer, each in a view of its own with an
// accessor, and the mesh in the given material.
func (parts *islandParts) add(test *testing.T, mesh islandMesh, material int) {
	minimum, maximum := positionBounds(mesh.positions)
	parts.bufferViews = append(parts.bufferViews, map[string]any{"buffer": 0, "byteOffset": parts.buffer.Len(), "byteLength": len(mesh.positions) * 4})
	if err := binary.Write(&parts.buffer, binary.LittleEndian, mesh.positions); err != nil {
		test.Fatal(err)
	}
	parts.bufferViews = append(parts.bufferViews, map[string]any{"buffer": 0, "byteOffset": parts.buffer.Len(), "byteLength": len(mesh.indices) * 2})
	if err := binary.Write(&parts.buffer, binary.LittleEndian, mesh.indices); err != nil {
		test.Fatal(err)
	}
	for parts.buffer.Len()%4 != 0 {
		parts.buffer.WriteByte(0)
	}
	parts.accessors = append(parts.accessors,
		map[string]any{"bufferView": len(parts.bufferViews) - 2, "componentType": 5126, "count": len(mesh.positions) / 3, "type": "VEC3", "min": minimum, "max": maximum},
		map[string]any{"bufferView": len(parts.bufferViews) - 1, "componentType": 5123, "count": len(mesh.indices), "type": "SCALAR"})
	parts.meshes = append(parts.meshes, map[string]any{"primitives": []any{map[string]any{
		"attributes": map[string]any{"POSITION": len(parts.accessors) - 2}, "indices": len(parts.accessors) - 1, "material": material}}})
}

// positionBounds are the smallest and largest x, y and z of xyz triples, which glTF asks of a
// position accessor.
func positionBounds(positions []float32) (minimum, maximum [3]float32) {
	minimum, maximum = [3]float32{math.MaxFloat32, math.MaxFloat32, math.MaxFloat32}, [3]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
	for index, value := range positions {
		minimum[index%3], maximum[index%3] = min(minimum[index%3], value), max(maximum[index%3], value)
	}
	return minimum, maximum
}

// islandDocument is the island's glTF document over its parts: the nodes with their label and
// ground, the materials, and the sea and wind in the scene's extras.
func islandDocument(parts *islandParts) map[string]any {
	return map[string]any{
		"asset": map[string]any{"version": "2.0", "generator": "go-renderer's loaders tests (tutorial_island_test.go)"},
		"scene": 0,
		"scenes": []any{map[string]any{"nodes": []int{0, 1}, "extras": map[string]any{"environment": map[string]any{
			"water": map[string]any{"level": 1, "size": 2000, "shallow": []float32{0.1, 0.5, 0.55, 1}, "deep": []float32{0.02, 0.12, 0.25, 1}},
			"wind":  map[string]any{"direction": []float32{1, 0, 0.3}, "strength": 0.5},
		}}}},
		"nodes": []any{
			map[string]any{"name": "island", "mesh": 0, "extras": map[string]any{"ground": true}},
			map[string]any{"name": "lighthouse", "mesh": 1, "translation": []float32{0, 4, 0}, "children": []int{2},
				"extras": map[string]any{"label": "North Point", "icon": "lightbulb", "badge": "lit"}},
			map[string]any{"name": "lamp", "mesh": 2, "translation": []float32{0, 8, 0}},
		},
		"meshes": parts.meshes,
		"materials": []any{
			map[string]any{"name": "grass", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float32{0.45, 0.6, 0.3, 1}},
				"extras": map[string]any{"texture": "grass", "textureScale": 0.25}},
			map[string]any{"name": "whitewash", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float32{0.9, 0.9, 0.85, 1}}},
			map[string]any{"name": "lamp", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float32{1, 0.85, 0.3, 1}},
				"extras": map[string]any{"kind": "glow"}},
		},
		"accessors":   parts.accessors,
		"bufferViews": parts.bufferViews,
		"buffers":     []any{map[string]any{"byteLength": parts.buffer.Len()}},
	}
}

// Lesson 6 opens docs/3-the-quest/island.glb, so the file there is the one this test writes:
// `go test ./loaders -run TutorialsIsland -update-island` writes it again after a change here.
func TestTheTutorialsIslandIsTheOneItsMakerWrites(test *testing.T) {
	made := islandFile(test)
	if *updateTutorialIsland {
		if err := os.WriteFile(tutorialIslandPath, made, 0o644); err != nil {
			test.Fatal(err)
		}
	}
	kept, err := os.ReadFile(tutorialIslandPath)
	if err != nil {
		test.Fatal(err)
	}
	if !bytes.Equal(kept, made) {
		test.Error("docs/3-the-quest/island.glb is not the island this test makes: run it with -update-island")
	}
}

// Lesson 6's checkpoint promises that the island's label, sea and walkable ground come with the
// file, and its code finds the lamp by name.
func TestTheTutorialsIslandBringsItsLabelSeaGroundAndLamp(test *testing.T) {
	world, err := LoadScene(tutorialIslandPath)
	if err != nil {
		test.Fatal(err)
	}
	if world.Environment.Water == nil || world.Environment.Water.Level != 1 {
		test.Errorf("the sea is %+v, want one at a level of 1", world.Environment.Water)
	}
	if height, onGround := world.GroundHeight(0, 0); !onGround || math.Abs(float64(height)-islandHillHeight) > 0.01 {
		test.Errorf("the ground in the middle is %v (found %v), want %v", height, onGround, islandHillHeight)
	}
	if labels := world.Overlay.Labels; len(labels) != 1 || labels[0].Text != "North Point" {
		test.Errorf("the labels are %+v, want North Point", labels)
	}
	lamp := findIslandNode(world.Nodes, "lamp")
	if lamp == nil || lamp.Mesh == nil || lamp.Mesh.Material.Kind != scene.GlowKind {
		test.Errorf("the lamp is %+v, want a glowing mesh", lamp)
	}
}

// findIslandNode is lesson 6's findNode.
func findIslandNode(nodes []*scene.Node, name string) *scene.Node {
	for _, node := range nodes {
		if node.Name == name {
			return node
		}
		if found := findIslandNode(node.Children, name); found != nil {
			return found
		}
	}
	return nil
}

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
