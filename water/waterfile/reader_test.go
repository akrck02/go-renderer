package waterfile

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/akrck02/go-renderer/gltf"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/water"
)

// The quest's island, made before the water package, opens with the sea its extras describe,
// drawn by this package and not by the core.
func TestTheIslandFileOpensWithItsSea(test *testing.T) {
	world, err := gltf.LoadScene("../../docs/3-the-quest/island.glb", NewReader())
	if err != nil {
		test.Fatal(err)
	}
	sea := water.SeaIn(world)
	if sea == nil {
		test.Fatal("the island has no sea")
	}
	if world.Environment.Water != nil {
		test.Error("the core draws a second sea")
	}
	surface, _ := sea.Nodes()
	if level := sea.LevelAt(0, 0); level != 1 || surface.Mesh.Material.BaseColor != (graphics.Vector{0.02, 0.12, 0.25, 1}) {
		test.Errorf("the sea lies at %v, in %v; want the file's 1, and its deep colour", level, surface.Mesh.Material.BaseColor)
	}
}

// A file's water materials take the package's shadings, one shared by all its rivers, with the
// sea's waves, and its tide is read from its accessors.
func TestAFilesRiversAndTideAreReadFromItsExtras(test *testing.T) {
	world, err := gltf.LoadScene(waterDocument(test), NewReader())
	if err != nil {
		test.Fatal(err)
	}
	river, other := world.Nodes[0].Mesh.Material, world.Nodes[1].Mesh.Material
	if river.Shading == nil || river.Shading != other.Shading || !river.Transparent {
		test.Fatal("the rivers do not share one translucent river shading")
	}
	sea := water.SeaIn(world)
	if sea.WaveLength() != 2 || river.Shading.Parameters != water.River(2).Parameters {
		test.Errorf("the rivers' waves are not the sea's, %v long", sea.WaveLength())
	}
	if level := sea.LevelAt(0, 0); math.Abs(float64(level-(1+0.5*float32(math.Cos(0.25))))) > 1e-5 {
		test.Errorf("the tide lifts the sea to %v", level)
	}
}

// waterDocument writes a made-up glTF file, and gives its path: two river triangles and a sea
// whose tide has one cell.
func waterDocument(test *testing.T) string {
	test.Helper()
	var data bytes.Buffer
	for _, value := range []float32{0, 0, 0, 1, 0, 0, 0, 0, 1, 0.5, 0} { // a triangle, then the two grids
		if err := binary.Write(&data, binary.LittleEndian, value); err != nil {
			test.Fatal(err)
		}
	}
	document := waterGLTF(data.Bytes())
	encoded, err := json.Marshal(document)
	if err != nil {
		test.Fatal(err)
	}
	path := filepath.Join(test.TempDir(), "water.gltf")
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		test.Fatal(err)
	}
	return path
}

// waterGLTF is the made-up file's JSON, its buffer of data inside it.
func waterGLTF(data []byte) map[string]any {
	river := map[string]any{"name": "river", "extras": map[string]any{"kind": "water"}}
	variation := map[string]any{"minimum": []any{-1, -1}, "maximum": []any{1, 1}, "columns": 1, "rows": 1,
		"inPhase": 1, "inQuadrature": 2, "angle": 0.25}
	water := map[string]any{"level": 1, "size": 100, "waveLength": 2, "variation": variation}
	return map[string]any{
		"asset":     map[string]any{"version": "2.0"},
		"materials": []any{river, river},
		"meshes": []any{
			map[string]any{"primitives": []any{map[string]any{"attributes": map[string]any{"POSITION": 0}, "material": 0}}},
			map[string]any{"primitives": []any{map[string]any{"attributes": map[string]any{"POSITION": 0}, "material": 1}}},
		},
		"nodes": []any{map[string]any{"mesh": 0}, map[string]any{"mesh": 1}},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3", "min": []any{0, 0, 0}, "max": []any{1, 0, 1}},
			map[string]any{"bufferView": 1, "componentType": 5126, "count": 1, "type": "SCALAR"},
			map[string]any{"bufferView": 2, "componentType": 5126, "count": 1, "type": "SCALAR"},
		},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteLength": 36},
			map[string]any{"buffer": 0, "byteOffset": 36, "byteLength": 4},
			map[string]any{"buffer": 0, "byteOffset": 40, "byteLength": 4},
		},
		"buffers": []any{map[string]any{"byteLength": len(data),
			"uri": "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(data)}},
		"scenes": []any{map[string]any{"nodes": []any{0, 1}, "extras": map[string]any{"environment": map[string]any{"water": water}}}},
		"scene":  0,
	}
}
