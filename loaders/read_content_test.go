package loaders

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
)

// gridGLB is a .glb of one mesh, a grid of side × side vertices in two triangles a square:
// a scene large enough that how it is read shows in what it takes.
func gridGLB(test *testing.T, side int) []byte {
	test.Helper()
	var data bytes.Buffer
	for row := range side {
		for column := range side {
			binary.Write(&data, binary.LittleEndian, [3]float32{float32(column), 0, float32(row)})
		}
	}
	positionBytes := data.Len()
	for row := range side - 1 {
		for column := range side - 1 {
			corner := uint32(row*side + column)
			binary.Write(&data, binary.LittleEndian, [6]uint32{corner, corner + 1, corner + uint32(side) + 1,
				corner, corner + uint32(side) + 1, corner + uint32(side)})
		}
	}
	document := map[string]any{
		"asset": map[string]any{"version": "2.0"}, "scene": 0, "scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":   []any{map[string]any{"mesh": 0}},
		"meshes":  []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0}, "indices": 1}}}},
		"buffers": []any{map[string]any{"byteLength": data.Len()}},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteLength": positionBytes},
			map[string]any{"buffer": 0, "byteOffset": positionBytes, "byteLength": data.Len() - positionBytes},
		},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": side * side, "type": "VEC3",
				"min": []float32{0, 0, 0}, "max": []float32{float32(side - 1), 0, float32(side - 1)}},
			map[string]any{"bufferView": 1, "componentType": 5125, "count": 6 * (side - 1) * (side - 1), "type": "SCALAR"},
		},
	}
	jsonData, err := json.Marshal(document)
	if err != nil {
		test.Fatal(err)
	}
	return glbContainer(jsonData, data.Bytes())
}

// bytesAllocatedBy is how many bytes work allocates in all, collected or not.
func bytesAllocatedBy(work func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	work()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// A scene a program embeds is read from its bytes (ReadScene) with no more memory than the same
// scene from a file: at its length, in one piece. Read in a list that doubled as it went, a
// 15 MB scene took 20 MB more, which a web page's memory keeps once it has grown.
func TestASceneReadFromItsBytesTakesNoMoreThanFromAFile(test *testing.T) {
	content := gridGLB(test, 256)
	path := filepath.Join(test.TempDir(), "grid.glb")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		test.Fatal(err)
	}
	var failed error
	fromFile := bytesAllocatedBy(func() { _, failed = LoadScene(path) })
	if failed != nil {
		test.Fatal(failed)
	}
	fromBytes := bytesAllocatedBy(func() { _, failed = ReadScene(bytes.NewReader(content)) })
	if failed != nil {
		test.Fatal(failed)
	}
	if slack := uint64(len(content) / 4); fromBytes > fromFile+slack {
		test.Errorf("reading %d bytes took %d bytes from a reader and %d from a file", len(content), fromBytes, fromFile)
	}
}

// claimsToBeLong is a reader that says it holds more than it does.
type claimsToBeLong struct{ length int }

func (reader claimsToBeLong) Len() int { return reader.length }
func (reader claimsToBeLong) Read([]byte) (int, error) {
	return 0, errors.New("read although too long")
}

// A reader that says it holds more than the loader reads is refused before anything is read or
// allocated for it.
func TestAReaderLongerThanTheLargestFileIsRefusedUnread(test *testing.T) {
	if strconv.IntSize == 32 {
		test.Skip("a 32-bit int cannot say a length past the largest file")
	}
	extra := 1 // a variable, so the sum is not a constant that a 32-bit build refuses
	_, err := ReadScene(claimsToBeLong{length: largestFileBytes + extra})
	if !errors.Is(err, FileTooLarge) {
		test.Errorf("a reader of %d bytes: %v, not %s", largestFileBytes+extra, err, FileTooLarge.Name())
	}
}

// saysItIsLong is a reader whose Len claims far more than it holds.
type saysItIsLong struct {
	*bytes.Reader
	claimed int
}

func (reader saysItIsLong) Len() int { return reader.claimed }

// A Len is only a first guess: a reader that claims a gigabyte and holds a scene of a few hundred
// bytes sets aside no more than trustedLengthBytes for it, and the scene loads.
func TestAReaderThatClaimsMoreThanItHoldsCostsNoMoreThanTheTrustedLength(test *testing.T) {
	document, data := sharedMeshTwice()
	content := readFileForTest(test, writeGLB(test, document, data))
	var err error
	allocated := bytesAllocatedBy(func() {
		_, err = ReadScene(saysItIsLong{Reader: bytes.NewReader(content), claimed: 1 << 30})
	})
	if err != nil {
		test.Fatal(err)
	}
	if allocated > 2*trustedLengthBytes {
		test.Errorf("a reader claiming a gigabyte made the loader allocate %d bytes", allocated)
	}
}
