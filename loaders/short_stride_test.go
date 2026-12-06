package loaders

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/akrck02/go-renderer/failure"
)

// strideScene is a .glb whose one accessor, of positions, reads count elements a stride apart
// from a buffer view of 64 bytes.
func strideScene(test *testing.T, stride, count int) []byte {
	test.Helper()
	document := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []any{map[string]any{"byteLength": 64}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteLength": 64, "byteStride": stride}},
		"accessors": []any{map[string]any{"bufferView": 0, "componentType": componentFloat,
			"count": count, "type": "VEC3"}},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]any{"POSITION": 0}}}}},
		"nodes":  []any{map[string]any{"mesh": 0}},
		"scenes": []any{map[string]any{"nodes": []any{0}}},
	}
	jsonData, err := json.Marshal(document)
	if err != nil {
		test.Fatal(err)
	}
	return glbContainer(jsonData, make([]byte, 64))
}

// A stride shorter than an element (glTF's ACCESSOR_SMALL_BYTESTRIDE) would read elements that
// overlap, and with a large count lets a 32-bit size overflow: it is refused with invalid-gltf.
// A stride of the element's own size still reads.
func TestAStrideShorterThanItsElementsIsRefused(test *testing.T) {
	if _, err := ReadScene(bytes.NewReader(strideScene(test, 1, 3))); !failure.Is(err, InvalidGLTF) {
		test.Errorf("a stride of 1 for 12-byte positions gave %v, want %v", err, InvalidGLTF)
	}
	if _, err := ReadScene(bytes.NewReader(strideScene(test, 12, 3))); err != nil {
		test.Errorf("a stride of the positions' own 12 bytes gave %v", err)
	}
}
