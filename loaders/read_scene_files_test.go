package loaders

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// namedFileDocuments are scenes that each name a file one way: a texture's picture, a buffer and
// a sky image, all named name. Each document's own vertices are in its binary chunk.
func namedFileDocuments(test *testing.T, name string) map[string][]byte {
	test.Helper()
	positions, uvs := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 1, 0), littleEndianFloats(0, 0, 1, 0, 0, 1)
	chunk := slices.Concat(positions, uvs)
	textured := texturedTriangle(uvs, positions, map[string]any{"uri": name})
	textured["buffers"] = []any{map[string]any{"byteLength": len(chunk)}}
	buffered := map[string]any{"asset": map[string]any{"version": "2.0"}, "scene": 0,
		"scenes": []any{map[string]any{"nodes": []int{}}}, "buffers": []any{map[string]any{"uri": name, "byteLength": 4}}}
	sky := map[string]any{"asset": map[string]any{"version": "2.0"}, "scene": 0, "scenes": []any{map[string]any{"nodes": []int{},
		"extras": map[string]any{"environment": map[string]any{"sky": map[string]any{"nightImage": name}}}}}}
	documents := map[string][]byte{}
	for what, document := range map[string]map[string]any{"a texture's picture": textured, "a buffer": buffered, "a sky image": sky} {
		encoded, err := json.Marshal(document)
		if err != nil {
			test.Fatal(err)
		}
		documents[what] = glbContainer(encoded, chunk)
	}
	return documents
}

// writeEveryNamedFile writes the picture every name form reaches, from a working folder inside
// parent: beside it, one folder up, and at an absolute path. A picture serves as a buffer's bytes
// too, so a refusal can only come from the name, never from a missing or broken file.
func writeEveryNamedFile(test *testing.T, parent string) {
	test.Helper()
	for _, path := range []string{filepath.Join(parent, "work", "picture.png"), filepath.Join(parent, "picture.png")} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			test.Fatal(err)
		}
		writeTestPanorama(test, path)
	}
}

// ReadScene is for a scene that arrived as bytes (over a network, inside a program), which nobody
// chose as a file on this disk: it may name no file at all, only what it carries. Every file it
// can name, in every form a name takes, is refused with InvalidGLTF, though each file is there;
// the same scenes carrying the picture in a data URI are read.
func TestASceneReadFromBytesReadsNoFileItNames(test *testing.T) {
	parent := test.TempDir()
	writeEveryNamedFile(test, parent)
	test.Chdir(filepath.Join(parent, "work"))
	absolute := filepath.ToSlash(filepath.Join(parent, "picture.png"))
	carried := "data:image/png;base64," + base64.StdEncoding.EncodeToString(twoPixelPNG(test))
	for what, content := range namedFileDocuments(test, carried) {
		if _, err := ReadScene(bytes.NewReader(content)); err != nil {
			test.Fatalf("%s the scene carries: %v", what, err)
		}
	}
	for _, name := range []string{"picture.png", "../picture.png", "%2E%2E/picture.png", absolute, "file://" + absolute} {
		for what, content := range namedFileDocuments(test, name) {
			if _, err := ReadScene(bytes.NewReader(content)); !errors.Is(err, InvalidGLTF) {
				test.Errorf("%s named %q: ReadScene gave %v; want %s", what, name, err, InvalidGLTF.Name())
			}
		}
	}
}
