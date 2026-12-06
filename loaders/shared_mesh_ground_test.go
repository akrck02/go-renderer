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

// The node marked walkable and the one that is not show the very same mesh: the mark is the
// node's (scene.Node.Ground), so the mesh is uploaded once, as a mesh shared by nodes is.
func TestANodeMarkedAsGroundSharesItsMesh(test *testing.T) {
	document, data := sharedMeshTwice()
	world, err := LoadScene(writeGLB(test, document, data))
	if err != nil {
		test.Fatal(err)
	}
	path, roof := world.Nodes[0], world.Nodes[1]
	if path.Mesh != roof.Mesh {
		test.Error("the node marked as ground shows a mesh of its own, which a backend uploads again")
	}
	if !path.Ground || roof.Ground || path.Mesh.Ground {
		test.Errorf("ground marks: path %v, roof %v, mesh %v; want only the path's", path.Ground, roof.Ground, path.Mesh.Ground)
	}
}

// Two nodes marked as ground and one not, all showing one mesh, keep that one mesh: a scene of a
// path placed a thousand times keeps one mesh, not a thousand and one.
func TestNodesMarkedAsGroundShareOneMesh(test *testing.T) {
	document, data := sharedMeshTwice()
	nodes := document["nodes"].([]any)
	document["nodes"] = append(nodes, map[string]any{"name": "path again", "mesh": 0, "translation": []float32{0, 0, 100}, "extras": map[string]any{"ground": true}})
	document["scenes"] = []any{map[string]any{"nodes": []int{0, 1, 2}}}
	world, err := LoadScene(writeGLB(test, document, data))
	if err != nil {
		test.Fatal(err)
	}
	path, roof, pathAgain := world.Nodes[0], world.Nodes[1], world.Nodes[2]
	if path.Mesh != pathAgain.Mesh || path.Mesh != roof.Mesh {
		test.Error("the three nodes do not share one mesh")
	}
	if !path.Ground || !pathAgain.Ground || roof.Ground {
		test.Errorf("ground marks: path %v, path again %v, roof %v; want the two paths'", path.Ground, pathAgain.Ground, roof.Ground)
	}
}
