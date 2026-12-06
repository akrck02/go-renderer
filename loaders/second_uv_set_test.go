package loaders

import (
	"slices"
	"testing"
)

// Hunter q, round 75: a base colour laid with the second UV set, when there is no first.

// A mesh with only TEXCOORD_1, normalized unsigned bytes, whose base colour names texCoord 1, gets
// those UVs read from 0 to 1, as the texture is laid with them.
func TestANormalizedSecondUVSetAloneLaysTheTexture(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	uvs := []byte{0, 0, 255, 0, 0, 255, 0, 0} // three pairs, padded to four bytes
	picture := twoPixelPNG(test)
	document := texturedTriangle(uvs, positions, map[string]any{"bufferView": 2, "mimeType": "image/png"})
	document["bufferViews"].([]any)[2].(map[string]any)["byteLength"] = len(picture)
	document["accessors"].([]any)[1] = map[string]any{"bufferView": 1, "componentType": 5121, "normalized": true, "count": 3, "type": "VEC2"}
	for _, mesh := range document["meshes"].([]any) {
		mesh.(map[string]any)["primitives"].([]any)[0].(map[string]any)["attributes"] = map[string]int{"POSITION": 0, "TEXCOORD_1": 1}
	}
	onSecond := map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 0, "texCoord": 1}}}
	document["materials"] = []any{onSecond, onSecond}
	binaryData := append(append(append([]byte{}, positions...), uvs...), picture...)
	document["buffers"] = []any{map[string]any{"byteLength": len(binaryData)}}
	loaded, err := LoadScene(writeGLB(test, document, binaryData))
	if err != nil {
		test.Fatal(err)
	}
	for index, node := range loaded.Nodes {
		if !slices.Equal(node.Mesh.UVs, []float32{0, 0, 1, 0, 0, 1}) {
			test.Errorf("mesh %d has UVs %v, want TEXCOORD_1's from 0 to 1", index, node.Mesh.UVs)
		}
	}
}
