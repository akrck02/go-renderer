package loaders

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// writeGLTF writes a .gltf document (JSON, its buffers beside it or in data URIs) into a folder.
func writeGLTF(test *testing.T, folder string, document map[string]any) string {
	test.Helper()
	content, err := json.Marshal(document)
	if err != nil {
		test.Fatal(err)
	}
	path := filepath.Join(folder, "triangle.gltf")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		test.Fatal(err)
	}
	return path
}

func firstVertexX(test *testing.T, world *scene.Scene) float32 {
	test.Helper()
	if len(world.Nodes) != 1 || world.Nodes[0].Mesh == nil {
		test.Fatal("the triangle was not read")
	}
	return world.Nodes[0].Mesh.Vertex(1)[0]
}

var trianglePositions = littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)

func TestAGLTFWithItsBufferBesideItIsRead(test *testing.T) {
	folder := test.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "triangle.bin"), trianglePositions, 0o600); err != nil {
		test.Fatal(err)
	}
	document := triangleDocument(trianglePositions)
	document["buffers"].([]any)[0].(map[string]any)["uri"] = "triangle.bin"
	world, err := LoadScene(writeGLTF(test, folder, document))
	if err != nil {
		test.Fatal(err)
	}
	if x := firstVertexX(test, world); x != 10 {
		test.Fatalf("the second corner is at x = %v", x)
	}
}

// Blender's "glTF Embedded" and many sample files carry their buffers as data URIs.
func TestAGLTFWithItsBufferInADataURIIsRead(test *testing.T) {
	test.Skip("hunter: loadExternalBuffers opens every buffer URI as a file, so a .gltf whose buffer is a data URI (data:application/octet-stream;base64,...), valid glTF that Blender writes, fails with loaders.file-not-read; only textures read data URIs (severity 2)")
	document := triangleDocument(trianglePositions)
	document["buffers"].([]any)[0].(map[string]any)["uri"] = "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(trianglePositions)
	world, err := LoadScene(writeGLTF(test, test.TempDir(), document))
	if err != nil {
		test.Fatal(err)
	}
	if x := firstVertexX(test, world); x != 10 {
		test.Fatalf("the second corner is at x = %v", x)
	}
}

// A URI is percent-encoded: a buffer file named "my triangle.bin" is written "my%20triangle.bin".
func TestABufferURIWithAnEncodedSpaceIsRead(test *testing.T) {
	test.Skip("hunter: buffer URIs are opened as written, without percent-decoding, so a buffer file with a space in its name (written my%20triangle.bin, as glTF's URIs must be) is file-not-read; a texture's picture beside the file is opened the same way (severity 2)")
	folder := test.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "my triangle.bin"), trianglePositions, 0o600); err != nil {
		test.Fatal(err)
	}
	document := triangleDocument(trianglePositions)
	document["buffers"].([]any)[0].(map[string]any)["uri"] = "my%20triangle.bin"
	if _, err := LoadScene(writeGLTF(test, folder, document)); err != nil {
		test.Fatal(err)
	}
}

// A sparse accessor changes some elements of its base values: here the second corner moves.
func TestASparseAccessorReplacesTheElementsItNames(test *testing.T) {
	test.Skip("hunter: accessors' sparse substitutions are not read, and nothing says so: a mesh whose positions are stored sparse keeps its base values, silently wrong (severity 2)")
	replacement := littleEndianFloats(20, 0, 0)
	indices := []byte{1, 0} // one unsigned short: element 1
	buffer := append(append(append([]byte{}, trianglePositions...), replacement...), indices...)
	document := triangleDocument(buffer)
	document["bufferViews"] = []any{
		map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": len(trianglePositions)},
		map[string]any{"buffer": 0, "byteOffset": len(trianglePositions), "byteLength": len(replacement)},
		map[string]any{"buffer": 0, "byteOffset": len(trianglePositions) + len(replacement), "byteLength": len(indices)},
	}
	document["accessors"].([]any)[0].(map[string]any)["sparse"] = map[string]any{
		"count":   1,
		"indices": map[string]any{"bufferView": 2, "componentType": 5123},
		"values":  map[string]any{"bufferView": 1},
	}
	folder := test.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "triangle.bin"), buffer, 0o600); err != nil {
		test.Fatal(err)
	}
	document["buffers"].([]any)[0].(map[string]any)["uri"] = "triangle.bin"
	world, err := LoadScene(writeGLTF(test, folder, document))
	if err != nil {
		test.Fatal(err)
	}
	if x := firstVertexX(test, world); x != 20 {
		test.Fatalf("the replaced corner is at x = %v, want 20", x)
	}
}

func TestInterleavedPositionsAreReadByTheirStride(test *testing.T) {
	// each vertex: x, y, z and a fourth float another attribute would use
	buffer := littleEndianFloats(0, 0, 0, -1, 10, 0, 0, -1, 0, 10, 10, -1)
	document := triangleDocument(buffer)
	document["bufferViews"].([]any)[0].(map[string]any)["byteStride"] = 16
	folder := test.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "triangle.bin"), buffer, 0o600); err != nil {
		test.Fatal(err)
	}
	document["buffers"].([]any)[0].(map[string]any)["uri"] = "triangle.bin"
	world, err := LoadScene(writeGLTF(test, folder, document))
	if err != nil {
		test.Fatal(err)
	}
	mesh := world.Nodes[0].Mesh
	if second, third := mesh.Vertex(1), mesh.Vertex(2); second[0] != 10 || third[1] != 10 || third[2] != 10 {
		test.Fatalf("got corners %v and %v; want (10, 0, 0) and (0, 10, 10)", second, third)
	}
}
