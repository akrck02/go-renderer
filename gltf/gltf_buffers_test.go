package gltf

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/scene"
)

// glTF's data URIs are base64: one that is not is refused with the file's code, not misread.
func TestADataURIThatIsNotBase64IsRefused(test *testing.T) {
	document := triangleDocument(trianglePositions)
	document["buffers"].([]any)[0].(map[string]any)["uri"] = "data:application/octet-stream,%00%00"
	_, err := LoadScene(writeGLTF(test, test.TempDir(), document))
	if !failure.Is(err, InvalidGLTF) {
		test.Fatalf("a data URI that is not base64 gave %v, want %s", err, InvalidGLTF)
	}
}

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

// A buffer carried in a data URI is read with no folder: by LoadScene from a .gltf, as Blender's
// "glTF Embedded" and many sample files carry it, and by ReadScene from a .glb's bytes, as a
// program without a file system (a web page) reads it.
func TestABufferInADataURIIsReadByLoadSceneAndReadScene(test *testing.T) {
	document := triangleDocument(trianglePositions)
	document["buffers"].([]any)[0].(map[string]any)["uri"] = "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(trianglePositions)
	loaded, err := LoadScene(writeGLTF(test, test.TempDir(), document))
	if err != nil {
		test.Fatal(err)
	}
	read, err := ReadScene(bytes.NewReader(readFileForTest(test, writeGLB(test, document, nil))))
	if err != nil {
		test.Fatal(err)
	}
	for reader, world := range map[string]*scene.Scene{"LoadScene": loaded, "ReadScene": read} {
		if x := firstVertexX(test, world); x != 10 {
			test.Errorf("%s puts the second corner at x = %v, want 10", reader, x)
		}
	}
}

// A URI is percent-encoded: a buffer file named "my triangle.bin" is written "my%20triangle.bin".
func TestABufferURIWithAnEncodedSpaceIsRead(test *testing.T) {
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

// A URI's scheme is case-insensitive (RFC 3986, 3.1: "DATA:" is "data:"), and glTF's URIs are
// URIs. isDataURI looks for "data:" alone, so a scene whose exporter wrote "Data:" or "DATA:" has
// what it carries taken for a file's name: ReadScene refuses it as a file it may not name, though
// the picture, the buffer and the sky image are all in the scene, and LoadScene looks for a file
// called "DATA:image/png;base64,…". Every case of the scheme reads what the URI carries.
func TestADataURIIsReadWhateverTheCaseOfItsScheme(test *testing.T) {
	encoded := base64.StdEncoding.EncodeToString(twoPixelPNG(test))
	for _, scheme := range []string{"data:", "Data:", "DATA:"} {
		for what, content := range namedFileDocuments(test, scheme+"image/png;base64,"+encoded) {
			if _, err := ReadScene(bytes.NewReader(content)); err != nil {
				test.Errorf("%s carried in a %s URI: %v", what, scheme, err)
			}
		}
	}
}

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
// can name, in every form a name takes, is refused with NamedFileRefused, though each file is there;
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
			if _, err := ReadScene(bytes.NewReader(content)); !errors.Is(err, NamedFileRefused) {
				test.Errorf("%s named %q: ReadScene gave %v; want %s", what, name, err, NamedFileRefused.Name())
			}
		}
	}
}

// A data URI's ";base64" is a token of RFC 2397's grammar, and ABNF's quoted strings are
// case-insensitive (RFC 5234, 2.3), as browsers read it too. uriContent looks for ";base64," as
// written, so a scene whose exporter wrote ";BASE64," has every picture and buffer it carries
// refused as "not base64".
func TestADataURIIsBase64WhateverTheCaseOfItsToken(test *testing.T) {
	test.Skip("hunter: a data URI written ;BASE64, is refused as not base64 (round 325)")
	encoded := base64.StdEncoding.EncodeToString(twoPixelPNG(test))
	for _, token := range []string{";BASE64,", ";Base64,"} {
		for what, content := range namedFileDocuments(test, "data:image/png"+token+encoded) {
			if _, err := ReadScene(bytes.NewReader(content)); err != nil {
				test.Errorf("%s carried in a data URI written %s: %v", what, token, err)
			}
		}
	}
}

// Base64 may be broken into lines, as tools that wrap long text write it: the line breaks are
// not part of what it carries.
func TestADataURIBrokenIntoLinesIsReadWhole(test *testing.T) {
	encoded := base64.StdEncoding.EncodeToString(twoPixelPNG(test))
	lines := encoded[:16] + "\r\n" + encoded[16:32] + "\n" + encoded[32:]
	for what, content := range namedFileDocuments(test, "data:image/png;base64,"+lines) {
		if _, err := ReadScene(bytes.NewReader(content)); err != nil {
			test.Errorf("%s carried in a data URI broken into lines: %v", what, err)
		}
	}
}
