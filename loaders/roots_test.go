package loaders

import "testing"

func TestANodeLoopInAFileWithoutScenesIsInvalidGLTF(test *testing.T) {
	test.Skip("hunter: without scenes, roots are the parentless nodes, so a loop of nodes has none and loads as an empty scene with no error (severity 2)")
	expectInvalidGLTF(test, func(document map[string]any) {
		delete(document, "scenes")
		delete(document, "scene")
		document["nodes"] = append(document["nodes"].([]any), map[string]any{"name": "back", "children": []int{0}})
		document["nodes"].([]any)[0].(map[string]any)["children"] = []int{1}
	})
}

func TestANegativeSceneNumberIsNotAPanic(test *testing.T) {
	test.Skip("hunter: \"scene\": -1 passes the check against the scenes' count and panics with index out of range (severity 3)")
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	document := triangleDocument(positions)
	document["scene"] = -1
	if err := readBrokenScene(test, document, positions); err != nil {
		test.Fatalf("%v, wanted the file read from its parentless nodes", err)
	}
}

func TestIndicesWithoutABufferViewAndAHugeCountAreInvalidGLTF(test *testing.T) {
	test.Skip("hunter: an index accessor with no buffer view and a count of 2^62 panics in make (severity 3)")
	expectInvalidGLTF(test, func(document map[string]any) {
		document["accessors"] = append(document["accessors"].([]any),
			map[string]any{"componentType": 5125, "count": 1 << 62, "type": "SCALAR"})
		primitive := document["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)
		primitive["indices"] = 1
	})
}
