package loaders

import (
	"bytes"
	"errors"
	"os"
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

func TestABufferViewWithANegativeOffsetIsInvalidGLTF(test *testing.T) {
	test.Skip("hunter: a buffer view with a negative byteOffset passes the end check and panics slicing (severity 3)")
	expectInvalidGLTF(test, func(document map[string]any) {
		document["bufferViews"].([]any)[0].(map[string]any)["byteOffset"] = -4
	})
}

func TestABufferViewWithANegativeLengthIsInvalidGLTF(test *testing.T) {
	test.Skip("hunter: a buffer view with a negative byteLength panics slicing (severity 3)")
	expectInvalidGLTF(test, func(document map[string]any) {
		view := document["bufferViews"].([]any)[0].(map[string]any)
		view["byteOffset"], view["byteLength"] = 8, -4
	})
}

func TestAnAccessorWhoseCountOverflowsItsEndIsInvalidGLTF(test *testing.T) {
	test.Skip("hunter: a count of 2^61 wraps the accessor's end below the view's length, passes the check and panics in make (severity 3)")
	expectInvalidGLTF(test, func(document map[string]any) {
		document["accessors"].([]any)[0].(map[string]any)["count"] = 1 << 61
	})
}

// countNodes counts a scene's nodes, children included.
func countNodes(nodes []*scene.Node) int {
	total := len(nodes)
	for _, node := range nodes {
		total += countNodes(node.Children)
	}
	return total
}

// TestNodesSharingAChildAreInvalidGLTF reads a chain of nodes where each lists the next one twice.
// glTF wants nodes to form trees (no node has two parents); built as a tree, the chain doubles at
// every node: 2^n nodes for a file of n. Twelve keep the test fast; thirty would never finish.
func TestNodesSharingAChildAreInvalidGLTF(test *testing.T) {
	test.Skip("hunter: a node listed twice as a child is copied for each listing, so a chain of n such nodes builds 2^n nodes (severity 3)")
	const chainLength = 12
	nodes := make([]any, chainLength)
	for number := range nodes {
		node := map[string]any{"name": "link"}
		if number+1 < chainLength {
			node["children"] = []int{number + 1, number + 1}
		}
		nodes[number] = node
	}
	document := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":  nodes,
	}
	content, err := os.ReadFile(writeGLB(test, document, nil))
	if err != nil {
		test.Fatal(err)
	}
	loaded, err := ReadScene(bytes.NewReader(content))
	if errors.Is(err, InvalidGLTF) {
		return
	}
	if err != nil {
		test.Fatal(err)
	}
	test.Fatalf("a file of %d nodes built %d nodes, not %s", chainLength, countNodes(loaded.Nodes), InvalidGLTF.Name())
}
