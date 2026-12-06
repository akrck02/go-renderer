package loaders

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// bigGrid is a document of one mesh of side×side quads: positions, normals and UVs as floats,
// and unsigned int indices, as an exporter writes a terrain.
func bigGrid(side int) (map[string]any, []byte) {
	data, indicesStart := gridData(side)
	return gridDocument(side, indicesStart, len(data)), data
}

// gridData is the grid's buffer: positions, normals, UVs and then the indices, which start at
// indicesStart bytes.
func gridData(side int) (data []byte, indicesStart int) {
	var buffer bytes.Buffer
	vertices := (side + 1) * (side + 1)
	for row := 0; row <= side; row++ {
		for column := 0; column <= side; column++ {
			binary.Write(&buffer, binary.LittleEndian, [3]float32{float32(column), 0, float32(row)})
		}
	}
	for range vertices {
		binary.Write(&buffer, binary.LittleEndian, [3]float32{0, 1, 0})
	}
	for row := 0; row <= side; row++ {
		for column := 0; column <= side; column++ {
			binary.Write(&buffer, binary.LittleEndian, [2]float32{float32(column) / float32(side), float32(row) / float32(side)})
		}
	}
	indicesStart = buffer.Len()
	for row := 0; row < side; row++ {
		for column := 0; column < side; column++ {
			corner := uint32(row*(side+1) + column)
			binary.Write(&buffer, binary.LittleEndian, [6]uint32{corner, corner + uint32(side) + 1, corner + 1,
				corner + 1, corner + uint32(side) + 1, corner + uint32(side) + 2})
		}
	}
	return buffer.Bytes(), indicesStart
}

// gridDocument is the glTF document of a grid whose buffer gridData made: one node, one mesh,
// and an accessor for each of its parts.
func gridDocument(side, indicesStart, bufferLength int) map[string]any {
	vertices := (side + 1) * (side + 1)
	indexCount := side * side * 6
	return map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":  []any{map[string]any{"name": "ground", "mesh": 0}},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{
			"attributes": map[string]int{"POSITION": 0, "NORMAL": 1, "TEXCOORD_0": 2}, "indices": 3}}}},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": vertices, "type": "VEC3"},
			map[string]any{"bufferView": 1, "componentType": 5126, "count": vertices, "type": "VEC3"},
			map[string]any{"bufferView": 2, "componentType": 5126, "count": vertices, "type": "VEC2"},
			map[string]any{"bufferView": 3, "componentType": 5125, "count": indexCount, "type": "SCALAR"},
		},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": vertices * 12},
			map[string]any{"buffer": 0, "byteOffset": vertices * 12, "byteLength": vertices * 12},
			map[string]any{"buffer": 0, "byteOffset": vertices * 24, "byteLength": vertices * 8},
			map[string]any{"buffer": 0, "byteOffset": indicesStart, "byteLength": indexCount * 4},
		},
		"buffers": []any{map[string]any{"byteLength": bufferLength}},
	}
}

// BenchmarkLoadingABigMesh loads a terrain of half a million triangles from a .glb file, as the
// viewer opens one.
func BenchmarkLoadingABigMesh(benchmark *testing.B) {
	document, data := bigGrid(500)
	text, err := json.Marshal(document)
	if err != nil {
		benchmark.Fatal(err)
	}
	path := filepath.Join(benchmark.TempDir(), "ground.glb")
	if err := os.WriteFile(path, glbContainer(text, data), 0o600); err != nil {
		benchmark.Fatal(err)
	}
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for range benchmark.N {
		if _, err := LoadScene(path); err != nil {
			benchmark.Fatal(err)
		}
	}
}
