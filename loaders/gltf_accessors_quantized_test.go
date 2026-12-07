package loaders

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/failure"
)

// quantizedTriangle is one triangle whose positions are unsigned shorts (1000 for one metre, undone
// by the node's scale of 0.001), its normals normalized bytes and its UVs normalized unsigned
// shorts, each attribute padded to four bytes as the extension asks.
func quantizedTriangle(test testing.TB) (map[string]any, []byte) {
	test.Helper()
	var data bytes.Buffer
	for _, position := range [][3]uint16{{0, 0, 0}, {1000, 0, 0}, {0, 0, 1000}} {
		binary.Write(&data, binary.LittleEndian, position)
		binary.Write(&data, binary.LittleEndian, uint16(0)) // padding
	}
	for range 3 {
		data.Write([]byte{0, 127, 0, 0}) // up, and a byte of padding
	}
	for _, uv := range [][2]uint16{{0, 0}, {65535, 0}, {0, 65535}} {
		binary.Write(&data, binary.LittleEndian, uv)
	}
	document := map[string]any{
		"asset":              map[string]any{"version": "2.0"},
		"extensionsUsed":     []string{"KHR_mesh_quantization"},
		"extensionsRequired": []string{"KHR_mesh_quantization"},
		"scene":              0,
		"scenes":             []any{map[string]any{"nodes": []int{0}}},
		"nodes":              []any{map[string]any{"name": "tile", "mesh": 0, "scale": []float32{0.001, 0.001, 0.001}}},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{
			"attributes": map[string]int{"POSITION": 0, "NORMAL": 1, "TEXCOORD_0": 2}}}}},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5123, "count": 3, "type": "VEC3"},
			map[string]any{"bufferView": 1, "componentType": 5120, "normalized": true, "count": 3, "type": "VEC3"},
			map[string]any{"bufferView": 2, "componentType": 5123, "normalized": true, "count": 3, "type": "VEC2"},
		},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": 24, "byteStride": 8},
			map[string]any{"buffer": 0, "byteOffset": 24, "byteLength": 12, "byteStride": 4},
			map[string]any{"buffer": 0, "byteOffset": 36, "byteLength": 12},
		},
		"buffers": []any{map[string]any{"byteLength": data.Len()}},
	}
	return document, data.Bytes()
}

// The quantized values load as glTF reads them, and the node keeps the scale that undoes them: a
// triangle one metre across, facing up, its UVs from 0 to 1.
func TestQuantizedAttributesLoadWithTheScaleThatUndoesThem(test *testing.T) {
	document, data := quantizedTriangle(test)
	loaded, err := LoadScene(writeGLB(test, document, data))
	if err != nil {
		test.Fatal(err)
	}
	node := loaded.Nodes[0]
	mesh := node.Mesh
	if mesh.Positions[3] != 1000 || mesh.Positions[8] != 1000 || mesh.Positions[4] != 0 {
		test.Errorf("positions %v, want the file's 0 and 1000", mesh.Positions)
	}
	if mesh.Normals[0] != 0 || mesh.Normals[1] != 1 || mesh.Normals[2] != 0 {
		test.Errorf("normals %v, want straight up", mesh.Normals)
	}
	if mesh.UVs[2] != 1 || mesh.UVs[5] != 1 || mesh.UVs[1] != 0 {
		test.Errorf("UVs %v, want 0 to 1", mesh.UVs)
	}
	corner := node.Transform.Apply(mesh.Vertex(1))
	if math.Abs(float64(corner[0])-1) > 1e-6 {
		test.Errorf("the far corner lies at %v, want one metre along x", corner)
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

// gltfpack quantizes UVs to normalized shorts over the range they span, and writes that range as a
// KHR_texture_transform on each texture (listed as used, not required). Ignored, the texture is
// stretched over the range: here the right half of the picture, scale 0.5 and offset 0.5, is laid
// over the whole triangle.
func TestQuantizedUVsKeepTheirTextureTransform(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	uvs := littleEndianFloats(0, 0, 1, 0, 0, 1)
	picture := twoPixelPNG(test)
	document := texturedTriangle(uvs, positions, map[string]any{"bufferView": 2, "mimeType": "image/png"})
	document["bufferViews"].([]any)[2].(map[string]any)["byteLength"] = len(picture)
	binaryData := slices.Concat(positions, uvs, picture)
	document["buffers"] = []any{map[string]any{"byteLength": len(binaryData)}}
	document["extensionsUsed"] = []string{"KHR_mesh_quantization", "KHR_texture_transform"}
	transformed := map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 0,
		"extensions": map[string]any{"KHR_texture_transform": map[string]any{"offset": []float32{0.5, 0}, "scale": []float32{0.5, 1}}}}}}
	document["materials"] = []any{transformed, transformed}
	content, err := os.ReadFile(writeGLB(test, document, binaryData))
	if err != nil {
		test.Fatal(err)
	}
	loaded, err := ReadScene(bytes.NewReader(content))
	if err != nil {
		test.Fatal(err)
	}
	mesh := loaded.Nodes[0].Mesh
	scale, offset := mesh.Material.TextureScale, mesh.Material.TextureOffset
	if scale == [2]float32{} {
		scale = [2]float32{1, 1}
	}
	if u := mesh.UVs[0]*scale[0] + offset[0]; u != 0.5 {
		test.Errorf("the corner at u = 0 reads the texture at u = %v, want 0.5", u)
	}
}

// A triangle written as KHR_mesh_quantization does: 16-bit positions (padded to 8 bytes) with the
// center and scale in the node, 8-bit normals (padded to 4 bytes), 8-bit colors and 16-bit indices.
func TestSignedQuantizedPositionsAndNormalizedColoursAreRead(test *testing.T) {
	world, err := LoadScene(quantizedTriangleFile(test))
	if err != nil {
		test.Fatal(err)
	}
	node := world.Nodes[0]
	mesh := node.Mesh
	corner := node.Transform.Apply(mesh.Vertex(1))
	if math.Abs(float64(corner[0]-13.2767)) > 1e-3 || math.Abs(float64(corner[1]+3.2767)) > 1e-3 {
		test.Fatalf("dequantized corner %v", corner)
	}
	if mesh.Normals[1] != 1 || math.Abs(float64(mesh.Colors[1]-128.0/255)) > 1e-6 || len(mesh.Indices) != 3 || mesh.Indices[2] != 2 {
		test.Fatalf("normals %v colors %v indices %v", mesh.Normals[:3], mesh.Colors[:4], mesh.Indices)
	}
}

// quantizedTriangleFile writes the quantized triangle as a .gltf with its data in a .bin beside
// it, and returns the .gltf's path.
func quantizedTriangleFile(test *testing.T) string {
	directory := test.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "triangle.bin"), quantizedTriangleData(), 0o644); err != nil {
		test.Fatal(err)
	}
	path := filepath.Join(directory, "quantized.gltf")
	if err := os.WriteFile(path, []byte(quantizedTriangleDocument), 0o644); err != nil {
		test.Fatal(err)
	}
	return path
}

// quantizedTriangleData is the triangle's buffer: 16-bit positions padded to 8 bytes, 8-bit
// normals padded to 4, 8-bit colours and 16-bit indices.
func quantizedTriangleData() []byte {
	var data []byte
	for _, position := range [][3]int16{{-32767, -32767, 0}, {32767, -32767, 0}, {0, 32767, 0}} {
		for _, component := range position {
			data = binary.LittleEndian.AppendUint16(data, uint16(component))
		}
		data = append(data, 0, 0)
	}
	for range 3 {
		data = append(data, 0, 127, 0, 0) // normal (0, 1, 0)
	}
	for range 3 {
		data = append(data, 255, 128, 0, 255) // color
	}
	for _, index := range []uint16{0, 1, 2} {
		data = binary.LittleEndian.AppendUint16(data, index)
	}
	return data
}

// quantizedTriangleDocument is the triangle's glTF document: KHR_mesh_quantization's accessors,
// with the node's translation and scale undoing the positions' quantization.
const quantizedTriangleDocument = `{"asset": {"version": "2.0"}, "scene": 0,
		"extensionsUsed": ["KHR_mesh_quantization"], "extensionsRequired": ["KHR_mesh_quantization"],
		"buffers": [{"byteLength": 54, "uri": "triangle.bin"}],
		"bufferViews": [
			{"buffer": 0, "byteOffset": 0, "byteLength": 24, "byteStride": 8},
			{"buffer": 0, "byteOffset": 24, "byteLength": 12, "byteStride": 4},
			{"buffer": 0, "byteOffset": 36, "byteLength": 12},
			{"buffer": 0, "byteOffset": 48, "byteLength": 6}],
		"accessors": [
			{"bufferView": 0, "componentType": 5122, "count": 3, "type": "VEC3"},
			{"bufferView": 1, "componentType": 5120, "normalized": true, "count": 3, "type": "VEC3"},
			{"bufferView": 2, "componentType": 5121, "normalized": true, "count": 3, "type": "VEC4"},
			{"bufferView": 3, "componentType": 5123, "count": 3, "type": "SCALAR"}],
		"meshes": [{"primitives": [{"attributes": {"POSITION": 0, "NORMAL": 1, "COLOR_0": 2}, "indices": 3}]}],
		"nodes": [{"mesh": 0, "translation": [10, 0, 0], "scale": [0.0001, 0.0001, 0.0001]}],
		"scenes": [{"nodes": [0]}]}`
