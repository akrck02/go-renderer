package loaders

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/jpeg"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"runtime"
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
func TestASmallFileDeclaringMillionsOfInstancesIsRefusedAsDeclaringTooMuch(test *testing.T) {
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
	// a JPEG: a 32-bit machine reads its header at any size, and refuses a PNG's past 16,384²
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, image.NewGray(image.Rect(0, 0, 1, 1)), nil); err != nil {
		test.Fatal(err)
	}
	content := encoded.Bytes()
	const side, frameMarker = 20000, "\xff\xc0" // the frame: length, precision, height, width
	frame := bytes.Index(content, []byte(frameMarker))
	if frame < 0 {
		test.Fatal("the encoded JPEG has no baseline frame")
	}
	binary.BigEndian.PutUint16(content[frame+5:], side)
	binary.BigEndian.PutUint16(content[frame+7:], side)
	directory := test.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "sky.jpg"), content, 0o600); err != nil {
		test.Fatal(err)
	}
	file := &gltfFile{content: gltfContent{directory: directory}}
	if _, err := file.content.readImage("sky.jpg"); !errors.Is(err, ImageNotDecoded) || !errors.Is(err, draw2d.PictureTooLarge) {
		test.Errorf("%v, not %s over %s", err, ImageNotDecoded.Name(), draw2d.PictureTooLarge.Name())
	}
}

// largestAllocationForAKilobyteFile is what reading a .glb of about a kilobyte may allocate.
const largestAllocationForAKilobyteFile = 1 << 30

// A file of about a kilobyte does not allocate gigabytes: an accessor with no buffer view is
// zeros, up to 16 million elements of them, and it is read again for every node that names it,
// so eight instanced nodes naming two such accessors allocate 3.3 GB, and twice as many nodes
// twice as much.
func TestAccessorsOfZerosNamedByManyNodesDoNotAllocateGigabytes(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	document := triangleDocument(positions)
	const zeros = 1 << 22
	document["accessors"] = append(document["accessors"].([]any),
		map[string]any{"componentType": 5126, "count": zeros, "type": "VEC3"},
		map[string]any{"componentType": 5126, "count": zeros, "type": "VEC4"})
	instancing := map[string]any{"EXT_mesh_gpu_instancing": map[string]any{
		"attributes": map[string]int{"TRANSLATION": 1, "SCALE": 1, "ROTATION": 2}}}
	const nodes = 8
	var nodeList []any
	var roots []int
	for node := range nodes {
		nodeList = append(nodeList, map[string]any{"mesh": 0, "extensions": instancing})
		roots = append(roots, node)
	}
	document["nodes"] = nodeList
	document["scenes"] = []any{map[string]any{"nodes": roots}}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	err := readBrokenScene(test, document, positions)
	runtime.ReadMemStats(&after)
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > largestAllocationForAKilobyteFile {
		test.Errorf("a kilobyte .glb allocated %d MB (%v)", allocated>>20, err)
	}
}

// pngChunk appends a PNG chunk: its length, kind, data and checksum.
func pngChunk(out *bytes.Buffer, kind string, data []byte) {
	binary.Write(out, binary.BigEndian, uint32(len(data)))
	out.WriteString(kind)
	out.Write(data)
	binary.Write(out, binary.BigEndian, crc32.ChecksumIEEE(append([]byte(kind), data...)))
}

// blackSquarePNG is a grey PNG of side × side black pixels, its rows compressed as they are
// written, so making it holds no more than a row: a few hundred kilobytes for 12,000 a side.
func blackSquarePNG(test *testing.T, side int) []byte {
	test.Helper()
	var out bytes.Buffer
	out.WriteString("\x89PNG\r\n\x1a\n")
	header := make([]byte, 13)
	binary.BigEndian.PutUint32(header[0:], uint32(side))
	binary.BigEndian.PutUint32(header[4:], uint32(side))
	header[8] = 8 // bits per sample; colour type 0 (grey) and the rest are zero
	pngChunk(&out, "IHDR", header)
	var compressed bytes.Buffer
	writer, err := zlib.NewWriterLevel(&compressed, zlib.BestCompression)
	if err != nil {
		test.Fatal(err)
	}
	row := make([]byte, side+1) // the filter byte, then the row
	for range side {
		if _, err := writer.Write(row); err != nil {
			test.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		test.Fatal(err)
	}
	pngChunk(&out, "IDAT", compressed.Bytes())
	pngChunk(&out, "IEND", nil)
	return out.Bytes()
}

// texturedTriangleWith is a .glb of one triangle whose material's texture is a picture in the file.
func texturedTriangleWith(test *testing.T, picture []byte) string {
	test.Helper()
	var data bytes.Buffer
	binary.Write(&data, binary.LittleEndian, []float32{0, 0, 0, 1, 0, 0, 0, 0, 1}) // positions
	binary.Write(&data, binary.LittleEndian, []float32{0, 0, 1, 0, 0, 1})          // texture coordinates
	data.Write(picture)
	return writeGLB(test, map[string]any{
		"asset":   map[string]any{"version": "2.0"},
		"buffers": []any{map[string]any{"byteLength": data.Len()}},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": 36},
			map[string]any{"buffer": 0, "byteOffset": 36, "byteLength": 24},
			map[string]any{"buffer": 0, "byteOffset": 60, "byteLength": len(picture)},
		},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3", "min": []float32{0, 0, 0}, "max": []float32{1, 0, 1}},
			map[string]any{"bufferView": 1, "componentType": 5126, "count": 3, "type": "VEC2"},
		},
		"images":    []any{map[string]any{"bufferView": 2, "mimeType": "image/png"}},
		"textures":  []any{map[string]any{"source": 0}},
		"materials": []any{map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 0}}}},
		"meshes":    []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]any{"POSITION": 0, "TEXCOORD_0": 1}, "material": 0}}}},
		"nodes":     []any{map[string]any{"mesh": 0}},
		"scenes":    []any{map[string]any{"nodes": []int{0}}},
		"scene":     0,
	}, data.Bytes())
}

// A file's pictures count against what reading it may allocate (DeclaresTooMuch past
// max(256 MiB, 64 bytes for each of the file's)), as its accessors do. A 140 KB .glb whose texture
// declares 12,000 × 12,000 pixels decodes them (144 MB of grey) and turns them into straight RGBA
// (576 MB more): over 700 MB from 140 KB, and a few such pictures in one file take gigabytes.
// The child that opens it may use 2 GB, so the test cannot take the machine's memory.
func TestAPicturesPixelsCountAgainstTheFilesAllowance(test *testing.T) {
	const side = 12000
	path := texturedTriangleWith(test, blackSquarePNG(test, side))
	printed, err := loadInChild(test, path)
	if err != nil || !strings.Contains(printed, "loaded: loaders.declares-too-much") {
		test.Errorf("a .glb with a %d² picture: the child ended with %v and printed:\n%.300s", side, err, printed)
	}
}

// LoadModel counts what it makes against the file's allowance, as LoadScene does: positions are
// decoded once (readAccessor), but buildModelMesh turns them into points again for every
// primitive that names them, and counts none. A file of 1.3 KB, 32 primitives naming one
// accessor of a million zero positions, makes 512 MiB of points and keeps them all; a thousand
// primitives would make 16 GiB. It is refused as declaring too much, or read within what the fuzz
// test lets a file allocate.
func TestAModelWhosePrimitivesShareTheirPositionsIsReadWithinItsAllowance(test *testing.T) {
	const primitives, positions = 32, 1 << 20
	document, data := maskedTriangle()
	document["accessors"] = []any{map[string]any{"componentType": 5126, "count": positions, "type": "VEC3"}}
	list := make([]any, primitives)
	for index := range list {
		list[index] = map[string]any{"attributes": map[string]int{"POSITION": 0}}
	}
	document["meshes"] = []any{map[string]any{"primitives": list}}
	path := writeGLB(test, document, data)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := LoadModel(path)
	runtime.ReadMemStats(&after)
	if err != nil && !errors.Is(err, DeclaresTooMuch) {
		test.Errorf("%v, not %s", err, DeclaresTooMuch.Name())
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; err == nil && allocated > mostBytesPerFuzzedFile {
		test.Errorf("a file of %d primitives sharing one accessor made %d MiB", primitives, allocated>>20)
	}
}
