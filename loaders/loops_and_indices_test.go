package loaders

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"testing"
)

func TestLargeUnsignedIndicesAreReadExactly(test *testing.T) {
	const index = 1<<24 + 1 // the first whole number a float32 cannot hold
	view := 0
	file := &gltfFile{content: gltfContent{buffers: [][]byte{binary.LittleEndian.AppendUint32(nil, index)}}}
	file.content.document.BufferViews = []gltfBufferViewDefinition{{ByteLength: 4}}
	file.content.document.Accessors = []gltfAccessorDefinition{{BufferView: &view, ComponentType: 5125, Count: 1, Type: "SCALAR"}}
	indices, err := file.content.readIndices(0, index+1)
	if err != nil {
		test.Fatal(err)
	}
	if indices[0] != index {
		test.Fatalf("index %d, want %d", indices[0], index)
	}
}

// insideTheLoop names the environment variable that makes the test below read the looping scene
// in a process of its own: a stack overflow cannot be recovered, and would stop the whole suite.
const insideTheLoop = "GO_RENDERER_HUNTER_NODE_LOOP"

func TestANodeThatIsItsOwnChildIsInvalidGLTF(test *testing.T) {
	if os.Getenv(insideTheLoop) == "1" {
		readNodeLoop(test)
		return
	}
	command := exec.Command(os.Args[0], "-test.run=^TestANodeThatIsItsOwnChildIsInvalidGLTF$")
	command.Env = append(os.Environ(), insideTheLoop+"=1")
	output, err := command.CombinedOutput()
	if err != nil {
		test.Fatalf("reading the scene stopped the process: %v\n%.400s", err, output)
	}
}

func readNodeLoop(test *testing.T) {
	document := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":  []any{map[string]any{"name": "loop", "children": []int{0}}},
	}
	content, err := os.ReadFile(writeGLB(test, document, nil))
	if err != nil {
		test.Fatal(err)
	}
	if _, err := ReadScene(bytes.NewReader(content)); !errors.Is(err, InvalidGLTF) {
		test.Fatalf("%v, not %s", err, InvalidGLTF.Name())
	}
}

func TestTwoNodesThatAreEachOthersChildAreInvalidGLTF(test *testing.T) {
	expectInvalidGLTF(test, func(document map[string]any) {
		document["nodes"] = append(document["nodes"].([]any), map[string]any{"name": "back", "children": []int{0}})
		document["nodes"].([]any)[0].(map[string]any)["children"] = []int{1}
	})
}

func TestIndicesStoredAsFloatsAreInvalidGLTF(test *testing.T) {
	view := 0
	file := &gltfFile{content: gltfContent{buffers: [][]byte{littleEndianFloats(0, 1, 2)}}}
	file.content.document.BufferViews = []gltfBufferViewDefinition{{ByteLength: 12}}
	file.content.document.Accessors = []gltfAccessorDefinition{{BufferView: &view, ComponentType: 5126, Count: 3, Type: "SCALAR"}}
	if _, err := file.content.readIndices(0, 3); !errors.Is(err, InvalidGLTF) {
		test.Fatalf("%v, not %s", err, InvalidGLTF.Name())
	}
}

func TestADeepChainOfNodesIsRead(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	document := triangleDocument(positions)
	const depth = 50
	nodes := make([]any, depth)
	for index := range nodes {
		node := map[string]any{"name": "link", "mesh": 0}
		if index+1 < depth {
			node["children"] = []int{index + 1}
		}
		nodes[index] = node
	}
	document["nodes"] = nodes
	if err := readBrokenScene(test, document, positions); err != nil {
		test.Fatal(err)
	}
}
