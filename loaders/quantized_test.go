package loaders

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"testing"

	"github.com/akrck02/go-renderer/failure"
)

// Hunter q, round 70: files made smaller with KHR_mesh_quantization, as gltfpack writes them.

// quantizedTriangle is one triangle whose positions are unsigned shorts (1000 for one metre, undone
// by the node's scale of 0.001), its normals normalized bytes and its UVs normalized unsigned
// shorts, each attribute padded to four bytes as the extension asks.
func quantizedTriangle(test *testing.T) (map[string]any, []byte) {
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
	test.Skip("hunter: LoadModel accepts KHR_mesh_quantization but reads no nodes, so quantized positions come out 1000 times too large (severity 2, pre-existing; 3dc39d6 now lists the extension as read)")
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
	test.Skip("hunter: KHR_texture_transform is not read, so UVs quantized by gltfpack land on the wrong part of the texture (severity 2, pre-existing)")
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	uvs := littleEndianFloats(0, 0, 1, 0, 0, 1)
	picture := twoPixelPNG(test)
	document := texturedTriangle(uvs, positions, map[string]any{"bufferView": 2, "mimeType": "image/png"})
	document["bufferViews"].([]any)[2].(map[string]any)["byteLength"] = len(picture)
	binaryData := append(append(append([]byte{}, positions...), uvs...), picture...)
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
