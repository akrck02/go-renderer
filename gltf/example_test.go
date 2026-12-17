package gltf_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"testing"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/gltf"
	"github.com/akrck02/go-renderer/graphics"
)

// triangleDocument is a glTF document with one triangle, laid flat on the ground. Its buffer is
// written into the document by %s: none for the .glb's own binary chunk, or a "uri" naming a file.
const triangleDocument = `{
	"asset": {"version": "2.0"},
	"buffers": [{"byteLength": 36%s}],
	"bufferViews": [{"buffer": 0, "byteLength": 36}],
	"accessors": [{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3",
		"min": [0, 0, 0], "max": [1, 0, 1]}],
	"meshes": [{"primitives": [{"attributes": {"POSITION": 0}}]}],
	"nodes": [{"name": "a tile", "mesh": 0}],
	"scenes": [{"nodes": [0]}],
	"scene": 0
}`

// The .glb container's words: its magic number and version, and the kinds of its chunks.
const (
	glbMagic       = 0x46546C67 // "glTF" read as a little-endian number
	glbVersion     = 2
	glbJSONChunk   = 0x4E4F534A // "JSON"
	glbBinaryChunk = 0x004E4942 // "BIN" and a zero byte
)

// glb packs a glTF document and its binary chunk (left out when empty) into the .glb container
// ReadScene reads: a 12-byte header, then each chunk's length, kind and bytes, padded to four.
func glb(document string, chunk []byte) []byte {
	var file bytes.Buffer
	text := []byte(document)
	for len(text)%4 != 0 {
		text = append(text, ' ')
	}
	length := 12 + 8 + len(text)
	if len(chunk) > 0 {
		length += 8 + len(chunk)
	}
	write := func(values ...uint32) {
		for _, value := range values {
			_ = binary.Write(&file, binary.LittleEndian, value) // a bytes.Buffer does not fail
		}
	}
	write(glbMagic, glbVersion, uint32(length))
	write(uint32(len(text)), glbJSONChunk)
	file.Write(text)
	if len(chunk) > 0 {
		write(uint32(len(chunk)), glbBinaryChunk)
		file.Write(chunk)
	}
	return file.Bytes()
}

// ExampleReadScene reads a scene a program was handed as bytes (downloaded, embedded): it has no
// folder, so everything it holds must be inside it, as this triangle's corners are.
func ExampleReadScene() {
	var corners bytes.Buffer
	_ = binary.Write(&corners, binary.LittleEndian, []float32{0, 0, 0, 1, 0, 0, 0, 0, 1}) // a bytes.Buffer does not fail
	world, err := gltf.ReadScene(bytes.NewReader(glb(fmt.Sprintf(triangleDocument, ""), corners.Bytes())))
	if err != nil {
		fmt.Println(err)
		return
	}
	tile := world.Nodes[0]
	fmt.Println(tile.Name, "has", tile.Mesh.VertexCount(), "corners")
	// Output:
	// a tile has 3 corners
}

// ExampleReadScene_namedFile shows why bytes may name no file: nobody chose this document on this
// disk, so a buffer it names beside itself (or anywhere, ../ included) is refused, instead of
// being read from wherever the program happens to run. The refusal has a code of its own, which a
// broken document never gives, so a program can tell "open it with LoadScene" from "this file is
// damaged".
func ExampleReadScene_namedFile() {
	naming := fmt.Sprintf(triangleDocument, `, "uri": "../corners.bin"`)
	_, err := gltf.ReadScene(bytes.NewReader(glb(naming, nil)))
	fmt.Println(failure.CodeOf(err).Name())
	fmt.Println("broken:", errors.Is(err, gltf.InvalidGLTF))
	// Output:
	// loaders.named-file-refused
	// broken: false
}

// ExampleReadScene_namedFile says a buffer named beside the document is refused "with a code a
// program can check", and prints that the error is InvalidGLTF. Every broken document gives that
// code: the same triangle with its buffer missing altogether does too, and treating a named file
// as empty instead of refusing it keeps the example's output as it is. A program cannot tell by
// the code that ReadScene refused a file for the trust rule, so neither can the example: the
// refusal has a code a broken document does not give.
func TestReadScenesRefusalOfANamedFileIsToldApartByItsCode(test *testing.T) {
	_, refused := gltf.ReadScene(bytes.NewReader(glb(fmt.Sprintf(triangleDocument, `, "uri": "../corners.bin"`), nil)))
	_, broken := gltf.ReadScene(bytes.NewReader(glb(fmt.Sprintf(triangleDocument, ""), nil)))
	if refused == nil || broken == nil {
		test.Fatalf("refused %v, broken %v: want both to fail", refused, broken)
	}
	if failure.CodeOf(refused) == failure.CodeOf(broken) {
		test.Errorf("a named file is refused as %v, as a buffer missing altogether is (%v)", refused, broken)
	}
}

// ExampleExtraVector reads an extension's own extras as the loader reads its: what is missing,
// or not a number, keeps the fallback.
func ExampleExtraVector() {
	extras := map[string]any{"color": []any{0.5, "red"}, "glow": 2.0}
	fmt.Println(gltf.ExtraVector(extras, "color", graphics.Vector{1, 1, 1, 1}))
	fmt.Println(gltf.ExtraNumber(extras, "glow", 1), gltf.ExtraNumber(extras, "size", 1))
	// Output:
	// [0.5 1 1 1]
	// 2 1
}
