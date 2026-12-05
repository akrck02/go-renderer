package loaders

import (
	"os"
	"path/filepath"
	"testing"
)

// A scene named by its bare file name, as a command line in its folder gives it, finds the buffer
// beside it in the working directory.
func TestASceneGivenAsABareFileNameFindsItsBufferBesideIt(test *testing.T) {
	folder := test.TempDir()
	document := triangleDocument(trianglePositions)
	document["buffers"].([]any)[0].(map[string]any)["uri"] = "triangle.bin"
	if err := os.WriteFile(filepath.Join(folder, "triangle.bin"), trianglePositions, 0o600); err != nil {
		test.Fatal(err)
	}
	writeGLTF(test, folder, document)
	test.Chdir(folder)
	world, err := LoadScene("triangle.gltf")
	if err != nil {
		test.Fatal(err)
	}
	if x := firstVertexX(test, world); x != 10 {
		test.Fatalf("the second corner is at x = %v, want 10", x)
	}
}
