package loaders

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/akrck02/go-renderer/failure"
)

// Hunter q, round 121: 32-bit hazards. The 3DS builds through TinyGo, whose int is 32 bits;
// GOARCH=386 runs these tests with the same int. On 64 bits this test passes.

// farOffsetScene is a .glb of a hundred bytes whose one accessor starts at byte 2,147,483,647 of a
// buffer view four bytes long: the largest offset a 32-bit int holds.
func farOffsetScene(test *testing.T) []byte {
	test.Helper()
	document := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []any{map[string]any{"byteLength": 4}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteLength": 4}},
		"accessors": []any{map[string]any{"bufferView": 0, "byteOffset": 2147483647, "componentType": componentFloat,
			"count": 1, "type": "VEC3"}},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]any{"POSITION": 0}}}}},
		"nodes":  []any{map[string]any{"mesh": 0}},
		"scenes": []any{map[string]any{"nodes": []any{0}}},
	}
	jsonData, err := json.Marshal(document)
	if err != nil {
		test.Fatal(err)
	}
	return glbContainer(jsonData, []byte{0, 0, 0, 0})
}

// An accessor that starts far past its buffer view is refused with a code on 32 bits as on 64:
// the room after its first element, its view's length less its offset less the element, went
// below a 32-bit int's least and wrapped to a large number, the check passed, and reading the
// element panicked (slice bounds out of range [2147483647:4]).
func TestAnAccessorFarPastItsViewIsRefusedOn32Bits(test *testing.T) {
	test.Skip("hunter: on a 32-bit int, findAccessor's room (len(data) - byteOffset - element size) wraps past the least int to a large number for a byteOffset near 2^31, the bounds check passes, and ReadScene panics on a 100-byte file instead of returning invalid-gltf (severity 3, regression 59387b9)")
	_, err := ReadScene(bytes.NewReader(farOffsetScene(test)))
	if !failure.Is(err, InvalidGLTF) {
		test.Errorf("an accessor past its view gave %v, want %v", err, InvalidGLTF)
	}
}
