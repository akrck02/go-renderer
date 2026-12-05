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
	test.Skip("hunter: indices are read through float32, so 16777217 becomes 16777216 (severity 2)")
	const index = 1<<24 + 1 // the first whole number a float32 cannot hold
	view := 0
	file := &gltfFile{buffers: [][]byte{binary.LittleEndian.AppendUint32(nil, index)}}
	file.document.BufferViews = []gltfBufferViewDefinition{{ByteLength: 4}}
	file.document.Accessors = []gltfAccessorDefinition{{BufferView: &view, ComponentType: 5125, Count: 1, Type: "SCALAR"}}
	indices, err := file.readIndices(0)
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
	test.Skip("hunter: a node listed among its own children recurses until the stack overflows (severity 3)")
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
