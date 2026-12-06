package loaders

import "testing"

// Hunter q, round 131: indices stored as zeros (an accessor with no buffer view).

// An accessor with no buffer view holds zeros, which glTF allows for indices too. Every index must
// still name a vertex: a primitive of no vertices whose three indices are such zeros is refused,
// or a triangle points past the mesh's positions and the first question about the ground panics.
func TestZeroIndicesOfAMeshWithNoVerticesAreRefused(test *testing.T) {
	test.Skip("hunter: readIndices does not check indices stored as zeros (no buffer view) against the vertex count, so a primitive of no vertices loads with triangles past its positions and GroundHeight panics (severity 3, pre-existing)")
	document := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":  []any{map[string]any{"name": "floor", "mesh": 0, "extras": map[string]any{"ground": true}}},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0}, "indices": 1}}}},
		"accessors": []any{
			map[string]any{"componentType": 5126, "count": 0, "type": "VEC3"},
			map[string]any{"componentType": 5125, "count": 3, "type": "SCALAR"}, // no buffer view: zeros
		},
	}
	loaded, err := LoadScene(writeGLB(test, document, nil))
	if err != nil {
		return // refused: an index names no vertex
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Fatalf("the loaded floor's GroundHeight panicked: %v", recovered)
		}
	}()
	loaded.GroundHeight(0, 0)
}
