package loaders

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/akrck02/go-renderer/failure"
)

// brokenAccessors break the triangle document's accessor or buffer view, each in one way a file
// from a stranger may.
var brokenAccessors = map[string]func(document map[string]any){
	"an accessor naming a missing buffer view": func(document map[string]any) {
		document["accessors"].([]any)[0].(map[string]any)["bufferView"] = 7
	},
	"a buffer view naming a missing buffer": func(document map[string]any) {
		document["bufferViews"].([]any)[0].(map[string]any)["buffer"] = 3
	},
	"an accessor of a negative count": func(document map[string]any) {
		document["accessors"].([]any)[0].(map[string]any)["count"] = -1
	},
	"an accessor whose count overflows its end": func(document map[string]any) {
		document["accessors"].([]any)[0].(map[string]any)["count"] = uint64(1) << 61
	},
	"an accessor past its buffer view": func(document map[string]any) {
		document["bufferViews"].([]any)[0].(map[string]any)["byteLength"] = 12
	},
	"a buffer view at a negative offset": func(document map[string]any) {
		document["bufferViews"].([]any)[0].(map[string]any)["byteOffset"] = -4
	},
	"a buffer view of a negative length": func(document map[string]any) {
		view := document["bufferViews"].([]any)[0].(map[string]any)
		view["byteOffset"], view["byteLength"] = 8, -4
	},
	"indices of no buffer view and a huge count": func(document map[string]any) {
		document["accessors"] = append(document["accessors"].([]any),
			map[string]any{"componentType": 5125, "count": uint64(1) << 62, "type": "SCALAR"})
		primitive := document["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)
		primitive["indices"] = 1
	},
}

func TestABrokenAccessorOrBufferViewIsInvalidGLTF(test *testing.T) {
	for name, breakDocument := range brokenAccessors {
		test.Run(name, func(test *testing.T) { expectInvalidGLTF(test, breakDocument) })
	}
}

// Interleaved attributes are read a stride apart: the fourth float of each vertex is skipped.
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

func TestLargeUnsignedIndicesAreReadExactly(test *testing.T) {
	const index = 1<<24 + 1 // the first whole number a float32 cannot hold
	view := 0
	file := &gltfFile{content: gltfContent{buffers: [][]byte{binary.LittleEndian.AppendUint32(nil, index)}}}
	file.content.document.BufferViews = []gltfBufferViewDefinition{{ByteLength: 4}}
	file.content.document.Accessors = []gltfAccessorDefinition{{BufferView: &view, ComponentType: 5125, Count: 1, Type: "SCALAR"}}
	indices, err := file.content.readIndices(0, index+1)
	if err != nil {
		test.Fatal(err)
	}
	if indices[0] != index {
		test.Fatalf("index %d, want %d", indices[0], index)
	}
}

func TestIndicesStoredAsFloatsAreInvalidGLTF(test *testing.T) {
	view := 0
	file := &gltfFile{content: gltfContent{buffers: [][]byte{littleEndianFloats(0, 1, 2)}}}
	file.content.document.BufferViews = []gltfBufferViewDefinition{{ByteLength: 12}}
	file.content.document.Accessors = []gltfAccessorDefinition{{BufferView: &view, ComponentType: 5126, Count: 3, Type: "SCALAR"}}
	if _, err := file.content.readIndices(0, 3); !errors.Is(err, InvalidGLTF) {
		test.Fatalf("%v, not %s", err, InvalidGLTF.Name())
	}
}

func TestIndicesPastTheVerticesAreInvalidGLTF(test *testing.T) {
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

// readElementOneByOne is how elements were read before floats got a path of their own: each
// component through readComponent, at its own place.
func readElementOneByOne(values *accessorBytes, element int, into []float32) {
	for component := range values.components {
		into[component] = readComponent(values.at(element, component), values.ComponentType, values.Normalized)
	}
}

// Every component type, normalized or not, from one to sixteen components, packed or strided
// (odd strides too), from any offset, reads the same bits as one component at a time.
func TestReadingAnElementGivesTheBitsOfReadingEachComponent(test *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	const elements = 7
	for componentType, valueSize := range bytesPerComponent {
		for _, components := range []int{1, 2, 3, 4, 9, 16} {
			for _, normalized := range []bool{false, true} {
				for _, extraStride := range []int{0, 1, 3, 8} {
					stride := components*valueSize + extraStride
					start := random.IntN(5)
					data := make([]byte, start+elements*stride+components*valueSize)
					for index := range data {
						data[index] = byte(random.UintN(256))
					}
					values := accessorBytes{data: data, start: start, stride: stride, components: components, valueSize: valueSize}
					values.ComponentType, values.Normalized = componentType, normalized
					fast, slow := make([]float32, components), make([]float32, components)
					for element := range elements {
						values.readElement(element, fast)
						readElementOneByOne(&values, element, slow)
						for component := range components {
							if math.Float32bits(fast[component]) != math.Float32bits(slow[component]) {
								test.Fatalf("type %d, %d components, normalized %v, stride %d: element %d component %d reads %v, one by one %v",
									componentType, components, normalized, stride, element, component, fast[component], slow[component])
							}
						}
					}
				}
			}
		}
	}
}

// 32-bit hazards. The 3DS builds through TinyGo, whose int is 32 bits;
// GOARCH=386 runs these tests with the same int. On 64 bits this test passes.

// farOffsetScene is a .glb of a hundred bytes whose one accessor starts at byte 2,147,483,647 of a
// buffer view four bytes long: the largest offset a 32-bit int holds.
func farOffsetScene(test *testing.T) []byte {
	test.Helper()
	document := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []any{map[string]any{"byteLength": 4}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteLength": 4}},
		"accessors": []any{map[string]any{"bufferView": 0, "byteOffset": 2147483647, "componentType": componentFloat,
			"count": 1, "type": "VEC3"}},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]any{"POSITION": 0}}}}},
		"nodes":  []any{map[string]any{"mesh": 0}},
		"scenes": []any{map[string]any{"nodes": []any{0}}},
	}
	jsonData, err := json.Marshal(document)
	if err != nil {
		test.Fatal(err)
	}
	return glbContainer(jsonData, []byte{0, 0, 0, 0})
}

// An accessor that starts far past its buffer view is refused with a code on 32 bits as on 64:
// the room after its first element, its view's length less its offset less the element, went
// below a 32-bit int's least and wrapped to a large number, the check passed, and reading the
// element panicked (slice bounds out of range [2147483647:4]).
func TestAnAccessorFarPastItsViewIsRefusedOn32Bits(test *testing.T) {
	_, err := ReadScene(bytes.NewReader(farOffsetScene(test)))
	if !failure.Is(err, InvalidGLTF) {
		test.Errorf("an accessor past its view gave %v, want %v", err, InvalidGLTF)
	}
}

// strideScene is a .glb whose one accessor, of positions, reads count elements a stride apart
// from a buffer view of 64 bytes.
func strideScene(test *testing.T, stride, count int) []byte {
	test.Helper()
	document := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []any{map[string]any{"byteLength": 64}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteLength": 64, "byteStride": stride}},
		"accessors": []any{map[string]any{"bufferView": 0, "componentType": componentFloat,
			"count": count, "type": "VEC3"}},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]any{"POSITION": 0}}}}},
		"nodes":  []any{map[string]any{"mesh": 0}},
		"scenes": []any{map[string]any{"nodes": []any{0}}},
	}
	jsonData, err := json.Marshal(document)
	if err != nil {
		test.Fatal(err)
	}
	return glbContainer(jsonData, make([]byte, 64))
}

// A stride shorter than an element (glTF's ACCESSOR_SMALL_BYTESTRIDE) would read elements that
// overlap, and with a large count lets a 32-bit size overflow: it is refused with invalid-gltf.
// A stride of the element's own size still reads.
func TestAStrideShorterThanItsElementsIsRefused(test *testing.T) {
	if _, err := ReadScene(bytes.NewReader(strideScene(test, 1, 3))); !failure.Is(err, InvalidGLTF) {
		test.Errorf("a stride of 1 for 12-byte positions gave %v, want %v", err, InvalidGLTF)
	}
	if _, err := ReadScene(bytes.NewReader(strideScene(test, 12, 3))); err != nil {
		test.Errorf("a stride of the positions' own 12 bytes gave %v", err)
	}
}

// An accessor with no buffer view holds zeros, which glTF allows for indices too. Every index must
// still name a vertex: a primitive of no vertices whose three indices are such zeros is refused,
// or a triangle points past the mesh's positions and the first question about the ground panics.
func TestZeroIndicesOfAMeshWithNoVerticesAreRefused(test *testing.T) {
	document := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":  []any{map[string]any{"name": "floor", "mesh": 0, "extras": map[string]any{"ground": true}}},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0}, "indices": 1}}}},
		"accessors": []any{
			map[string]any{"componentType": 5126, "count": 0, "type": "VEC3"},
			map[string]any{"componentType": 5125, "count": 3, "type": "SCALAR"}, // no buffer view: zeros
		},
	}
	loaded, err := LoadScene(writeGLB(test, document, nil))
	if err != nil {
		return // refused: an index names no vertex
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Fatalf("the loaded floor's GroundHeight panicked: %v", recovered)
		}
	}()
	loaded.GroundHeight(0, 0)
}
