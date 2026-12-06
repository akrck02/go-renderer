package loaders

import "testing"

func TestANodeLoopInAFileWithoutScenesIsInvalidGLTF(test *testing.T) {
	expectInvalidGLTF(test, func(document map[string]any) {
		delete(document, "scenes")
		delete(document, "scene")
		document["nodes"] = append(document["nodes"].([]any), map[string]any{"name": "back", "children": []int{0}})
		document["nodes"].([]any)[0].(map[string]any)["children"] = []int{1}
	})
}

func TestANegativeSceneNumberIsNotAPanic(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	document := triangleDocument(positions)
	document["scene"] = -1
	if err := readBrokenScene(test, document, positions); err != nil {
		test.Fatalf("%v, wanted the file read from its parentless nodes", err)
	}
}

func TestIndicesWithoutABufferViewAndAHugeCountAreInvalidGLTF(test *testing.T) {
	expectInvalidGLTF(test, func(document map[string]any) {
		document["accessors"] = append(document["accessors"].([]any),
			map[string]any{"componentType": 5125, "count": uint64(1) << 62, "type": "SCALAR"})
		primitive := document["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)
		primitive["indices"] = 1
	})
}
