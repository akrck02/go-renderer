package gltf

import (
	"encoding/binary"
	"errors"
	"go/parser"
	"go/token"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

func TestAModelIsReadWithItsPositionsAndShortIndices(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 1, 0)
	indices := binary.LittleEndian.AppendUint16(nil, 0)
	indices = binary.LittleEndian.AppendUint16(indices, 1)
	indices = binary.LittleEndian.AppendUint16(indices, 2)
	data := slices.Concat(positions, indices)
	document := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0}, "indices": 1}}}},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"},
			map[string]any{"bufferView": 1, "componentType": 5123, "count": 3, "type": "SCALAR"},
		},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": len(positions)},
			map[string]any{"buffer": 0, "byteOffset": len(positions), "byteLength": len(indices)},
		},
		"buffers": []any{map[string]any{"byteLength": len(data)}},
	}
	model, err := LoadModel(writeGLB(test, document, data))
	if err != nil {
		test.Fatal(err)
	}
	if len(model.Meshes) != 1 {
		test.Fatalf("got %d meshes, want 1", len(model.Meshes))
	}
	mesh := model.Meshes[0]
	if len(mesh.Vertices) != 3 || mesh.Vertices[1] != (graphics.Vector{1, 0, 0, 1}) {
		test.Fatalf("vertices = %v", mesh.Vertices)
	}
	if len(mesh.Indices) != 3 || mesh.Indices[2] != 2 {
		test.Fatalf("indices = %v", mesh.Indices)
	}
}

func TestAMissingModelIsFileNotRead(test *testing.T) {
	if _, err := LoadModel("no-such-model.glb"); !errors.Is(err, FileNotRead) {
		test.Fatalf("got %v, want FileNotRead", err)
	}
}

// immediatePackage is the author's immediate-mode contract, which LoadModel returns a model of.
const immediatePackage = "github.com/akrck02/go-renderer/immediate"

// LoadModel is the only reason gltf imports the immediate-mode contract: the scene's loader
// knows nothing of it. Kept to one file, LoadModel can move to a package of its own, if its author
// wants it to, without the scene's loader changing.
func TestOnlyTheModelFileImportsTheImmediateContract(test *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		test.Fatal(err)
	}
	files := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == "model.go" {
			continue
		}
		parsed, err := parser.ParseFile(files, name, nil, parser.ImportsOnly)
		if err != nil {
			test.Fatal(err)
		}
		for _, imported := range parsed.Imports {
			if path, _ := strconv.Unquote(imported.Path.Value); path == immediatePackage {
				test.Errorf("%s imports the immediate contract; only model.go, for LoadModel, may", name)
			}
		}
	}
}

// LoadModel leaves the nodes out, so a quantized file reaches it without the scale that undoes its
// positions: the one-metre triangle comes out a kilometre across. glTF puts the dequantization in
// the node, so a loader that reads no nodes must refuse such a file, or apply the scale.
func TestAQuantizedFileIsRefusedOrUndoneByLoadModel(test *testing.T) {
	document, data := quantizedTriangle(test)
	model, err := LoadModel(writeGLB(test, document, data))
	if err != nil {
		if failure.CodeOf(err) == nil {
			test.Errorf("refused without a code: %v", err)
		}
		return
	}
	if x := model.Meshes[0].Vertices[1][0]; math.Abs(float64(x)-1) > 1e-6 {
		test.Errorf("the far corner lies at x = %v, want one metre", x)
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
