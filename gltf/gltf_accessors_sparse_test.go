package gltf

import (
	"encoding/base64"
	"errors"
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// sparseTriangle reads a triangle whose buffer, in a data URI, holds the given pieces one after
// another, each its own buffer view; accessors and the primitive come from the caller.
func sparseTriangle(test *testing.T, pieces [][]byte, accessors []any, primitive map[string]any) (*scene.Mesh, error) {
	test.Helper()
	var buffer []byte
	views := []any{}
	for _, piece := range pieces {
		views = append(views, map[string]any{"buffer": 0, "byteOffset": len(buffer), "byteLength": len(piece)})
		buffer = append(buffer, piece...)
		for len(buffer)%4 != 0 {
			buffer = append(buffer, 0)
		}
	}
	document := triangleDocument(buffer)
	document["bufferViews"] = views
	document["accessors"] = accessors
	document["meshes"] = []any{map[string]any{"primitives": []any{primitive}}}
	document["buffers"] = []any{map[string]any{"byteLength": len(buffer),
		"uri": "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(buffer)}}
	world, err := LoadScene(writeGLTF(test, test.TempDir(), document))
	if err != nil {
		return nil, err
	}
	return world.Nodes[0].Mesh, nil
}

func positionsOnly() map[string]any {
	return map[string]any{"attributes": map[string]int{"POSITION": 0}}
}

func sparseOn(accessor map[string]any, count, indicesView, valuesView int) map[string]any {
	accessor["sparse"] = map[string]any{"count": count,
		"indices": map[string]any{"bufferView": indicesView, "componentType": 5123},
		"values":  map[string]any{"bufferView": valuesView}}
	return accessor
}

func floatsEqual(got []float32, want ...float32) bool {
	if len(got) != len(want) {
		return false
	}
	for index := range got {
		if got[index] != want[index] {
			return false
		}
	}
	return true
}

func trianglesOf(mesh *scene.Mesh) [][3]uint32 {
	var triangles [][3]uint32
	mesh.ForEachTriangle(func(first, second, third uint32) { triangles = append(triangles, [3]uint32{first, second, third}) })
	return triangles
}

// A sparse accessor with no buffer view of its own starts from zeros (glTF's rule).
func TestASparseAccessorWithNoBaseStartsFromZeros(test *testing.T) {
	accessor := sparseOn(map[string]any{"componentType": 5126, "count": 3, "type": "VEC3"}, 2, 0, 1)
	mesh, err := sparseTriangle(test, [][]byte{{1, 0, 2, 0}, littleEndianFloats(10, 0, 0, 0, 10, 10)}, []any{accessor}, positionsOnly())
	if err != nil {
		test.Fatal(err)
	}
	if !floatsEqual(mesh.Positions, 0, 0, 0, 10, 0, 0, 0, 10, 10) {
		test.Fatalf("positions %v, want zeros but for the two substitutes", mesh.Positions)
	}
}

// Substitutes are placed by the element they name, not by their own order.
func TestSparseSubstitutesOutOfOrderLandOnTheirElements(test *testing.T) {
	accessor := sparseOn(map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"}, 2, 1, 2)
	mesh, err := sparseTriangle(test, [][]byte{trianglePositions, {2, 0, 1, 0}, littleEndianFloats(7, 0, 0, 8, 0, 0)}, []any{accessor}, positionsOnly())
	if err != nil {
		test.Fatal(err)
	}
	if !floatsEqual(mesh.Positions, 0, 0, 0, 8, 0, 0, 7, 0, 0) {
		test.Fatalf("positions %v, want element 2 at x 7 and element 1 at x 8", mesh.Positions)
	}
}

// A sparse index accessor changes which vertices a triangle joins, with or without a base.
func TestASparseIndexAccessorChangesTheTriangles(test *testing.T) {
	four := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10, 5, 5, 5)
	positions := map[string]any{"bufferView": 0, "componentType": 5126, "count": 4, "type": "VEC3"}
	indexed := map[string]any{"attributes": map[string]int{"POSITION": 0}, "indices": 1}
	withBase := sparseOn(map[string]any{"bufferView": 1, "componentType": 5123, "count": 3, "type": "SCALAR"}, 1, 2, 3)
	mesh, err := sparseTriangle(test, [][]byte{four, {0, 0, 1, 0, 2, 0}, {2, 0}, {3, 0}}, []any{positions, withBase}, indexed)
	if err != nil {
		test.Fatal(err)
	}
	if triangles := trianglesOf(mesh); len(triangles) != 1 || triangles[0] != [3]uint32{0, 1, 3} {
		test.Fatalf("triangles %v, want 0 1 3", triangles)
	}
	noBase := sparseOn(map[string]any{"componentType": 5123, "count": 3, "type": "SCALAR"}, 2, 1, 2)
	mesh, err = sparseTriangle(test, [][]byte{four, {1, 0, 2, 0}, {3, 0, 1, 0}}, []any{positions, noBase}, indexed)
	if err != nil {
		test.Fatal(err)
	}
	if triangles := trianglesOf(mesh); len(triangles) != 1 || triangles[0] != [3]uint32{0, 3, 1} {
		test.Fatalf("triangles %v, want 0 3 1", triangles)
	}
}

// A sparse accessor that cannot be read is refused, as glTF's rules make it invalid: substitutes
// naming the element past the last, indices that are not unsigned whole numbers, more
// substitutes than the accessor has elements, a negative count of them, or indices or values
// that an offset pushes past their buffer view.
func TestABrokenSparseAccessorIsInvalidGLTF(test *testing.T) {
	cases := []struct {
		name                        string
		count                       int
		indices                     []byte
		indexType                   int
		indicesOffset, valuesOffset int
	}{
		{"an index naming the element past the last", 1, []byte{3, 0}, 5123, 0, 0},
		{"indices stored as floats", 1, littleEndianFloats(1), 5126, 0, 0},
		{"more substitutes than elements", 4, []byte{0, 0, 1, 0, 2, 0, 2, 0}, 5123, 0, 0},
		{"a negative count", -1, []byte{0, 0}, 5123, 0, 0},
		{"indices pushed past their view", 1, []byte{2, 0}, 5123, 2, 0},
		{"indices starting past their view", 1, []byte{2, 0}, 5123, 4, 0},
		{"values pushed past their view", 1, []byte{2, 0}, 5123, 0, 4},
		{"values at a negative offset", 1, []byte{2, 0}, 5123, 0, -4},
	}
	read := func(count int, indices []byte, indexType, indicesOffset, valuesOffset int) error {
		accessor := sparseOn(map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"}, count, 1, 2)
		sparse := accessor["sparse"].(map[string]any)
		sparse["indices"].(map[string]any)["componentType"] = indexType
		sparse["indices"].(map[string]any)["byteOffset"] = indicesOffset
		sparse["values"].(map[string]any)["byteOffset"] = valuesOffset
		values := littleEndianFloats(make([]float32, 3*max(count, 1))...)
		_, err := sparseTriangle(test, [][]byte{trianglePositions, indices, values}, []any{accessor}, positionsOnly())
		return err
	}
	if err := read(1, []byte{2, 0}, 5123, 0, 0); err != nil { // the last element, as unsigned shorts
		test.Fatalf("a sparse accessor substituting its last element: %v", err)
	}
	for _, each := range cases {
		if err := read(each.count, each.indices, each.indexType, each.indicesOffset, each.valuesOffset); !errors.Is(err, InvalidGLTF) {
			test.Errorf("%s: %v, not %s", each.name, err, InvalidGLTF.Name())
		}
	}
}
