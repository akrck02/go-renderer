package loaders

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"testing"
)

// triangleDocument is a valid one-triangle .glb document; each case below breaks one part of it.
func triangleDocument(positions []byte) map[string]any {
	return map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []any{map[string]any{"nodes": []int{0}}},
		"nodes":       []any{map[string]any{"name": "triangle", "mesh": 0}},
		"meshes":      []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0}}}}},
		"accessors":   []any{map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": len(positions)}},
		"buffers":     []any{map[string]any{"byteLength": len(positions)}},
	}
}

// readBrokenScene reads a document from the bytes of a .glb, turning a panic into an error so a
// broken case fails its test instead of stopping the whole suite.
func readBrokenScene(test *testing.T, document map[string]any, positions []byte) (err error) {
	test.Helper()
	content, readError := os.ReadFile(writeGLB(test, document, positions))
	if readError != nil {
		test.Fatal(readError)
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panic: %v", recovered)
		}
	}()
	_, err = ReadScene(bytes.NewReader(content))
	return err
}

func expectInvalidGLTF(test *testing.T, breakDocument func(document map[string]any)) {
	test.Helper()
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	document := triangleDocument(positions)
	breakDocument(document)
	if err := readBrokenScene(test, document, positions); !errors.Is(err, InvalidGLTF) {
		test.Fatalf("%v, not %s", err, InvalidGLTF.Name())
	}
}

func TestTheValidTriangleDocumentIsRead(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	if err := readBrokenScene(test, triangleDocument(positions), positions); err != nil {
		test.Fatal(err)
	}
}

func TestAnAccessorNamingAMissingBufferViewIsInvalidGLTF(test *testing.T) {
	test.Skip("hunter: an accessor's bufferView past the list panics with index out of range (severity 3)")
	expectInvalidGLTF(test, func(document map[string]any) {
		document["accessors"].([]any)[0].(map[string]any)["bufferView"] = 7
	})
}

func TestABufferViewNamingAMissingBufferIsInvalidGLTF(test *testing.T) {
	test.Skip("hunter: a bufferView's buffer past the list panics with index out of range (severity 3)")
	expectInvalidGLTF(test, func(document map[string]any) {
		document["bufferViews"].([]any)[0].(map[string]any)["buffer"] = 3
	})
}

func TestASceneNamingAMissingRootNodeIsInvalidGLTF(test *testing.T) {
	test.Skip("hunter: a scene's root node past the list panics in buildNode; children are checked, roots are not (severity 3)")
	expectInvalidGLTF(test, func(document map[string]any) {
		document["scenes"] = []any{map[string]any{"nodes": []int{5}}}
	})
}

func TestAnAccessorWithANegativeCountIsInvalidGLTF(test *testing.T) {
	test.Skip("hunter: an accessor with a negative count panics in make (severity 3)")
	expectInvalidGLTF(test, func(document map[string]any) {
		document["accessors"].([]any)[0].(map[string]any)["count"] = -1
	})
}

func TestANegativeMaterialNumberIsNotAPanic(test *testing.T) {
	test.Skip("hunter: a primitive's material -1 passes the bound check and panics (severity 3)")
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	document := triangleDocument(positions)
	document["materials"] = []any{map[string]any{"name": "stone"}}
	primitive := document["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)
	primitive["material"] = -1
	if err := readBrokenScene(test, document, positions); err != nil && !errors.Is(err, InvalidGLTF) {
		test.Fatalf("%v, not nil or %s", err, InvalidGLTF.Name())
	}
}

func TestANegativeDetailMeshIsNotAPanic(test *testing.T) {
	test.Skip("hunter: a mesh's detail extras with mesh -1 pass the bound check and panic (severity 3)")
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	document := triangleDocument(positions)
	document["meshes"].([]any)[0].(map[string]any)["extras"] = map[string]any{"detail": []any{map[string]any{"mesh": -1}}}
	if err := readBrokenScene(test, document, positions); err != nil && !errors.Is(err, InvalidGLTF) {
		test.Fatalf("%v, not nil or %s", err, InvalidGLTF.Name())
	}
}

func TestIndicesPastTheVerticesAreInvalidGLTF(test *testing.T) {
	test.Skip("hunter: indices past the last vertex load without error; Bounds and ComputeNormals then panic (severity 3)")
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	indices := []byte{0, 0, 1, 0, 9, 0, 0, 0} // three unsigned shorts: 0, 1, 9 (padded to four bytes)
	document := triangleDocument(positions)
	document["accessors"] = append(document["accessors"].([]any),
		map[string]any{"bufferView": 1, "componentType": 5123, "count": 3, "type": "SCALAR"})
	document["bufferViews"] = append(document["bufferViews"].([]any),
		map[string]any{"buffer": 0, "byteOffset": len(positions), "byteLength": 6})
	document["buffers"] = []any{map[string]any{"byteLength": len(positions) + len(indices)}}
	primitive := document["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)
	primitive["indices"] = 1
	if err := readBrokenScene(test, document, append(positions, indices...)); !errors.Is(err, InvalidGLTF) {
		test.Fatalf("%v, not %s", err, InvalidGLTF.Name())
	}
}
