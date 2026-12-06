package loaders

import (
	"bytes"
	"encoding/binary"
	"os"
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 72: KHR_texture_transform on files where more than one mesh, or more than one
// UV set, is involved.

// loadTransformedTriangles loads texturedTriangle's two meshes, which share one UV accessor, with
// both materials moving their texture by the given transform, and the UVs given.
func loadTransformedTriangles(test *testing.T, uvs []byte, uvAccessor map[string]any, transform map[string]any) *scene.Scene {
	test.Helper()
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	picture := twoPixelPNG(test)
	document := texturedTriangle(uvs, positions, map[string]any{"bufferView": 2, "mimeType": "image/png"})
	document["bufferViews"].([]any)[2].(map[string]any)["byteLength"] = len(picture)
	binaryData := append(append(append([]byte{}, positions...), uvs...), picture...)
	document["buffers"] = []any{map[string]any{"byteLength": len(binaryData)}}
	document["extensionsUsed"] = []string{"KHR_texture_transform"}
	if uvAccessor != nil {
		document["accessors"].([]any)[1] = uvAccessor
	}
	transformed := map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 0,
		"extensions": map[string]any{"KHR_texture_transform": transform}}}}
	document["materials"] = []any{transformed, transformed}
	content, err := os.ReadFile(writeGLB(test, document, binaryData))
	if err != nil {
		test.Fatal(err)
	}
	loaded, err := ReadScene(bytes.NewReader(content))
	if err != nil {
		test.Fatal(err)
	}
	return loaded
}

// Two meshes made from one UV accessor, with one transform each, are each moved once. The
// transform is applied in place to the decoded values the first mesh is handed, and the second
// mesh gets a copy of those already moved values, then moves them again.
func TestUVsSharedByTwoMeshesAreTransformedOnceForEach(test *testing.T) {
	test.Skip("hunter: a UV accessor shared by two meshes is transformed twice for the second, which copies the first's moved UVs (severity 2, regression 22e2fa5)")
	loaded := loadTransformedTriangles(test, littleEndianFloats(0, 0, 1, 0, 0, 1), nil,
		map[string]any{"offset": []float32{0.5, 0}, "scale": []float32{0.5, 1}})
	want := []float32{0.5, 0, 1, 0, 0.5, 1}
	for index, node := range loaded.Nodes {
		if !slices.Equal(node.Mesh.UVs, want) {
			test.Errorf("mesh %d has UVs %v, want %v", index, node.Mesh.UVs, want)
		}
	}
}

// UVs quantized to normalized unsigned shorts are read in [0, 1] first, and the transform then
// maps them back to their range, as gltfpack writes them: 65535 is 1, scaled by 4 and moved by -1
// is 3.
func TestQuantizedUVsAreNormalizedBeforeTheyAreTransformed(test *testing.T) {
	var uvs bytes.Buffer
	binary.Write(&uvs, binary.LittleEndian, []uint16{0, 0, 65535, 0, 0, 65535})
	loaded := loadTransformedTriangles(test, uvs.Bytes(),
		map[string]any{"bufferView": 1, "componentType": 5123, "normalized": true, "count": 3, "type": "VEC2"},
		map[string]any{"offset": []float32{-1, 0}, "scale": []float32{4, 1}})
	if got := loaded.Nodes[0].Mesh.UVs; got[0] != -1 || got[2] != 3 || got[5] != 1 {
		test.Errorf("UVs %v, want u from -1 to 3 and v from 0 to 1", got)
	}
}

// A positive rotation turns UVs as glTF's sample viewers do (u' = cos u + sin v, v' = -sin u +
// cos v), after the scale and before the offset: (0, 1) scaled by 2 along v, turned a quarter and
// moved by (1, 0) lands at (3, 0).
func TestATransformScalesThenTurnsThenMoves(test *testing.T) {
	loaded := loadTransformedTriangles(test, littleEndianFloats(0, 0, 1, 0, 0, 1), nil,
		map[string]any{"offset": []float32{1, 0}, "scale": []float32{1, 2}, "rotation": 1.5707963267948966})
	got := loaded.Nodes[0].Mesh.UVs
	if d := got[4] - 3; d*d > 1e-10 || got[5]*got[5] > 1e-10 {
		test.Errorf("(0, 1) moved to (%v, %v), want (3, 0)", got[4], got[5])
	}
}

// A base colour texture that names texCoord 1 is read with TEXCOORD_1 (a second UV set, often
// laid out for a texture that differs from the first). TEXCOORD_0 is always taken.
func TestABaseColourOnTheSecondUVSetReadsTEXCOORD1(test *testing.T) {
	test.Skip("hunter: a base colour texture with texCoord 1 is laid with TEXCOORD_0 (severity 2, pre-existing)")
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	first := littleEndianFloats(0, 0, 0, 0, 0, 0)
	second := littleEndianFloats(0, 0, 1, 0, 0, 1)
	picture := twoPixelPNG(test)
	document := texturedTriangle(first, positions, map[string]any{"bufferView": 2, "mimeType": "image/png"})
	binaryData := append(append(append(append([]byte{}, positions...), first...), picture...), second...)
	views := document["bufferViews"].([]any)
	views[2].(map[string]any)["byteLength"] = len(picture)
	document["bufferViews"] = append(views, map[string]any{"buffer": 0, "byteOffset": len(positions) + len(first) + len(picture), "byteLength": len(second)})
	document["accessors"] = append(document["accessors"].([]any), map[string]any{"bufferView": 3, "componentType": 5126, "count": 3, "type": "VEC2"})
	document["buffers"] = []any{map[string]any{"byteLength": len(binaryData)}}
	for _, mesh := range document["meshes"].([]any) {
		mesh.(map[string]any)["primitives"].([]any)[0].(map[string]any)["attributes"] = map[string]int{"POSITION": 0, "TEXCOORD_0": 1, "TEXCOORD_1": 3}
	}
	onSecond := map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 0, "texCoord": 1}}}
	document["materials"] = []any{onSecond, onSecond}
	loaded, err := LoadScene(writeGLB(test, document, binaryData))
	if err != nil {
		test.Fatal(err)
	}
	if got := loaded.Nodes[0].Mesh.UVs; !slices.Equal(got, []float32{0, 0, 1, 0, 0, 1}) {
		test.Errorf("UVs %v, want TEXCOORD_1's", got)
	}
}
