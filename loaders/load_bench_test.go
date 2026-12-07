package loaders

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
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
	for row := range side {
		for column := range side {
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

// texturedGrid is bigGrid with a picture of side pixels in the file, worn by two materials whose
// textures name it with different samplers: the loader reads the picture once, counts its pixels
// against the file's allowance, decodes it and makes both textures, as a scene with a shared
// texture atlas makes them.
func texturedGrid(test testing.TB, gridSide, pictureSide int) (map[string]any, []byte) {
	document, data := bigGrid(gridSide)
	picture := image.NewNRGBA(image.Rect(0, 0, pictureSide, pictureSide))
	for y := range pictureSide {
		for x := range pictureSide {
			picture.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: uint8(x ^ y), A: 255})
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		test.Fatal(err)
	}
	pictureStart := len(data)
	data = append(data, encoded.Bytes()...)
	document["bufferViews"] = append(document["bufferViews"].([]any),
		map[string]any{"buffer": 0, "byteOffset": pictureStart, "byteLength": encoded.Len()})
	document["buffers"] = []any{map[string]any{"byteLength": len(data)}}
	document["images"] = []any{map[string]any{"bufferView": 4, "mimeType": "image/png"}}
	document["samplers"] = []any{map[string]any{}, map[string]any{"magFilter": 9728, "wrapS": 33071}}
	document["textures"] = []any{map[string]any{"source": 0, "sampler": 0}, map[string]any{"source": 0, "sampler": 1}}
	document["materials"] = []any{
		map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 0}}},
		map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 1}}},
	}
	primitive := document["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)
	second := map[string]any{"attributes": primitive["attributes"], "indices": primitive["indices"], "material": 1}
	primitive["material"] = 0
	document["meshes"].([]any)[0].(map[string]any)["primitives"] = []any{primitive, second}
	return document, data
}

// BenchmarkLoadingATexturedMesh loads a ground of twenty thousand triangles wearing a picture of
// 1024 × 1024 pixels through two textures: the time goes to reading, counting and decoding the
// picture, which the mesh's size alone does not show.
func BenchmarkLoadingATexturedMesh(benchmark *testing.B) {
	const gridSide, pictureSide = 100, 1024
	document, data := texturedGrid(benchmark, gridSide, pictureSide)
	text, err := json.Marshal(document)
	if err != nil {
		benchmark.Fatal(err)
	}
	path := filepath.Join(benchmark.TempDir(), "textured.glb")
	if err := os.WriteFile(path, glbContainer(text, data), 0o600); err != nil {
		benchmark.Fatal(err)
	}
	world, err := LoadScene(path)
	if err != nil {
		benchmark.Fatal(err)
	}
	first, second := world.Nodes[0].Mesh.Material.Texture, world.Nodes[0].Children[0].Mesh.Material.Texture
	if first == nil || second == nil || first == second || first.Picture != second.Picture {
		benchmark.Fatal("the two materials should wear two textures of one picture")
	}
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for range benchmark.N {
		if _, err := LoadScene(path); err != nil {
			benchmark.Fatal(err)
		}
	}
}
