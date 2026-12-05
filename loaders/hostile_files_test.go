package loaders

import (
	"bytes"
	"encoding/binary"
	"errors"
	"runtime"
	"testing"
)

// Hunter q, round 51: .glb files a stranger hands in.

// A .glb whose chunk says it is longer than the file is invalid glTF on every machine: on a 32-bit
// one (GOARCH=386, a 32-bit ARM board) the length read as an int is negative, passes the check
// that it fits and cuts the content backwards, a panic.
func TestAChunkLongerThanTheFileIsInvalidGLTFOnEveryMachine(test *testing.T) {
	test.Skip("hunter: a .glb chunk of length 0xFFFFFFF0 panics with slice bounds out of range on 32-bit (severity 1, pre-existing)")
	var content bytes.Buffer
	header := []uint32{glbMagic, 2, 32, 0xFFFFFFF0, glbJSONChunk, 0, 0, 0}
	if err := binary.Write(&content, binary.LittleEndian, header); err != nil {
		test.Fatal(err)
	}
	defer func() {
		if stop := recover(); stop != nil {
			test.Errorf("the .glb stops the program: %v", stop)
		}
	}()
	if _, err := ReadScene(bytes.NewReader(content.Bytes())); !errors.Is(err, InvalidGLTF) {
		test.Errorf("%v, not %s", err, InvalidGLTF.Name())
	}
}

// largestAllocationForAKilobyteFile is what reading a .glb of about a kilobyte may allocate.
const largestAllocationForAKilobyteFile = 1 << 30

// A file of about a kilobyte does not allocate gigabytes: an accessor with no buffer view is
// zeros, up to 16 million elements of them, and it is read again for every node that names it,
// so eight instanced nodes naming two such accessors allocate 3.3 GB, and twice as many nodes
// twice as much.
func TestAccessorsOfZerosNamedByManyNodesDoNotAllocateGigabytes(test *testing.T) {
	test.Skip("hunter: a 1 KB .glb of eight nodes instanced by accessors of zeros allocates 3.3 GB, more with each node (severity 2, pre-existing)")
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
