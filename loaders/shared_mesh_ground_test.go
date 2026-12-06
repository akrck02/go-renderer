package loaders

import "testing"

// Hunter q, round 109: one mesh placed by two nodes, as a file places the same rock or crate in
// many spots. A node's extras are that node's: "ground": true on one of them makes that one
// walkable, not every node that shows the mesh.

// sharedMeshTwice is a flat triangle at height 0 over (0, 0), (10, 0) and (0, 10), placed by two
// nodes: the first where it is, marked walkable, the second moved 100 along x, not marked.
func sharedMeshTwice() (map[string]any, []byte) {
	data := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 0, 10)
	return map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0, 1}}},
		"nodes": []any{
			map[string]any{"name": "path", "mesh": 0, "extras": map[string]any{"ground": true}},
			map[string]any{"name": "roof", "mesh": 0, "translation": []float32{100, 0, 0}},
		},
		"meshes":      []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0}}}}},
		"accessors":   []any{map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteLength": len(data)}},
		"buffers":     []any{map[string]any{"byteLength": len(data)}},
	}, data
}

// The node marked walkable is ground; the other node that shows the same mesh is not.
func TestANodesGroundMarkDoesNotReachAnotherNodeOfItsMesh(test *testing.T) {
	document, data := sharedMeshTwice()
	world, err := LoadScene(writeGLB(test, document, data))
	if err != nil {
		test.Fatal(err)
	}
	if _, found := world.GroundHeight(1, 1); !found {
		test.Error("the node marked walkable is not ground")
	}
	if height, found := world.GroundHeight(101, 1); found {
		test.Errorf("the unmarked node showing the same mesh is ground, at height %v", height)
	}
}

// Two nodes marked as ground that show one mesh show one walkable copy of it, and the unmarked
// node the mesh itself: a scene of a path placed a thousand times keeps two meshes, not a
// thousand and one.
func TestNodesMarkedAsGroundShareOneWalkableCopy(test *testing.T) {
	document, data := sharedMeshTwice()
	nodes := document["nodes"].([]any)
	document["nodes"] = append(nodes, map[string]any{"name": "path again", "mesh": 0, "translation": []float32{0, 0, 100}, "extras": map[string]any{"ground": true}})
	document["scenes"] = []any{map[string]any{"nodes": []int{0, 1, 2}}}
	world, err := LoadScene(writeGLB(test, document, data))
	if err != nil {
		test.Fatal(err)
	}
	path, roof, pathAgain := world.Nodes[0].Mesh, world.Nodes[1].Mesh, world.Nodes[2].Mesh
	if path != pathAgain || !path.Ground {
		test.Error("the two walkable nodes do not share one walkable mesh")
	}
	if roof == path || roof.Ground {
		test.Error("the unmarked node shows the walkable copy")
	}
}
