package loaders

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// instancedNodes makes a document's nodes each draw its mesh at the instances of two accessors of
// zeros, of count elements.
func instancedNodes(document map[string]any, nodes, count int) {
	document["accessors"] = append(document["accessors"].([]any),
		map[string]any{"componentType": 5126, "count": count, "type": "VEC3"},
		map[string]any{"componentType": 5126, "count": count, "type": "VEC4"})
	instancing := map[string]any{"EXT_mesh_gpu_instancing": map[string]any{
		"attributes": map[string]int{"TRANSLATION": 1, "SCALE": 1, "ROTATION": 2}}}
	var nodeList []any
	var roots []int
	for node := range nodes {
		nodeList = append(nodeList, map[string]any{"mesh": 0, "extensions": instancing})
		roots = append(roots, node)
	}
	document["nodes"] = nodeList
	document["scenes"] = []any{map[string]any{"nodes": roots}}
}

// A small file declaring more than its size allows is refused with its own code, which programs
// check, rather than read until the memory runs out.
func TestASmallFileDeclaringMillionsOfInstancesIsDeclaresTooMuch(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	document := triangleDocument(positions)
	instancedNodes(document, 8, 1<<22)
	if err := readBrokenScene(test, document, positions); !errors.Is(err, DeclaresTooMuch) {
		test.Errorf("%v, not %s", err, DeclaresTooMuch.Name())
	}
}

// Many nodes naming the same instancing accessors, within the allowance, are each read: the
// accessors are decoded once and every node gets all its instances.
func TestNodesSharingInstancingAccessorsAreEachRead(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	document := triangleDocument(positions)
	const nodes, instances = 8, 1000
	instancedNodes(document, nodes, instances)
	content, err := os.ReadFile(writeGLB(test, document, positions))
	if err != nil {
		test.Fatal(err)
	}
	world, err := ReadScene(bytes.NewReader(content))
	if err != nil {
		test.Fatal(err)
	}
	for index, node := range world.Nodes {
		if node.Instances == nil || len(node.Instances.Transforms) != instances {
			test.Errorf("node %d of %d does not have its %d instances", index+1, nodes, instances)
		}
	}
}

// Two primitives made from one positions accessor each keep their own positions: a program that
// changes one mesh must not move the other.
func TestMeshesMadeFromOneAccessorKeepTheirOwnPositions(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	document := triangleDocument(positions)
	primitive := map[string]any{"attributes": map[string]int{"POSITION": 0}}
	document["meshes"] = []any{map[string]any{"primitives": []any{primitive, primitive}}}
	content, err := os.ReadFile(writeGLB(test, document, positions))
	if err != nil {
		test.Fatal(err)
	}
	world, err := ReadScene(bytes.NewReader(content))
	if err != nil {
		test.Fatal(err)
	}
	first, second := world.Nodes[0].Mesh, world.Nodes[0].Children[0].Mesh
	first.Positions[0] = 50
	if second.Positions[0] != 0 {
		test.Error("changing one mesh's positions moved the other's")
	}
}

// A file with vertices that are not finite is read, and reported once, with its code, on
// log/slog's default logger.
func TestVerticesThatAreNotFiniteAreReportedOnceAndTheFileRead(test *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	defer slog.SetDefault(previous)
	notANumber := float32(math.NaN())
	positions := littleEndianFloats(0, 0, 0, notANumber, 0, 0, 0, 10, notANumber)
	document := triangleDocument(positions)
	primitive := map[string]any{"attributes": map[string]int{"POSITION": 0}}
	document["meshes"] = []any{map[string]any{"primitives": []any{primitive, primitive}}}
	if err := readBrokenScene(test, document, positions); err != nil {
		test.Fatalf("the file was refused: %v", err)
	}
	if told := strings.Count(logged.String(), VertexNotFinite.Name()); told != 1 {
		test.Errorf("%s was reported %d times, want once:\n%s", VertexNotFinite.Name(), told, logged.String())
	}
}

// A sky picture whose header declares more pixels than are read is refused before they are
// allocated, as a texture's is: the sky reads its panorama through draw2d.DecodePicture too.
func TestASkyPictureDeclaringTooManyPixelsIsRefused(test *testing.T) {
	var encoded bytes.Buffer
	if err := gif.Encode(&encoded, image.NewPaletted(image.Rect(0, 0, 1, 1), color.Palette{color.Black}), nil); err != nil {
		test.Fatal(err)
	}
	content := encoded.Bytes()
	const side = 20000
	binary.LittleEndian.PutUint16(content[6:], side) // the logical screen's width, then its height
	binary.LittleEndian.PutUint16(content[8:], side)
	directory := test.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "sky.gif"), content, 0o600); err != nil {
		test.Fatal(err)
	}
	file := &gltfFile{content: gltfContent{directory: directory}}
	if _, err := file.content.readImage("sky.gif"); !errors.Is(err, ImageNotDecoded) || !errors.Is(err, draw2d.PictureTooLarge) {
		test.Errorf("%v, not %s over %s", err, ImageNotDecoded.Name(), draw2d.PictureTooLarge.Name())
	}
}
