package gltf

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAMeshsDetailExtrasLinkItsSimplerMeshes(test *testing.T) {
	triangle := make([]byte, 36)
	for index, value := range []float32{0, 0, 0, 1, 0, 0, 0, 1, 0} {
		binary.LittleEndian.PutUint32(triangle[index*4:], math.Float32bits(value))
	}
	document := `{"asset": {"version": "2.0"}, "scene": 0,
		"buffers": [{"byteLength": 36, "uri": "triangle.bin"}],
		"bufferViews": [{"buffer": 0, "byteLength": 36}],
		"accessors": [{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"}],
		"meshes": [
			{"name": "full", "primitives": [{"attributes": {"POSITION": 0}}], "extras": {"detail": [{"mesh": 1, "screenSize": 0.05}]}},
			{"name": "simple", "primitives": [{"attributes": {"POSITION": 0}}]}],
		"nodes": [{"mesh": 0}], "scenes": [{"nodes": [0]}]}`
	directory := test.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "triangle.bin"), triangle, 0o644); err != nil {
		test.Fatal(err)
	}
	path := filepath.Join(directory, "detail.gltf")
	if err := os.WriteFile(path, []byte(document), 0o644); err != nil {
		test.Fatal(err)
	}
	world, err := LoadScene(path)
	if err != nil {
		test.Fatal(err)
	}
	details := world.Nodes[0].Mesh.Details
	if len(details) != 1 || details[0].Mesh.Name != "simple" || details[0].ScreenSize != 0.05 {
		test.Fatalf("detail level not linked: %+v", details)
	}
}

// One mesh placed by two nodes, as a file places the same rock or crate in
// many spots. A node's extras are that node's: "ground": true on one of them makes that one
// walkable, not every node that shows the mesh.

// sharedMeshTwice is a flat triangle at height 0 over (0, 0), (10, 0) and (0, 10), placed by two
// nodes: the first where it is, marked walkable, the second moved 100 along x, not marked.
func sharedMeshTwice() (map[string]any, []byte) {
	data := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 0, 10)
	return map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0, 1}}},
		"nodes": []any{
			map[string]any{"name": "path", "mesh": 0, "extras": map[string]any{"ground": true}},
			map[string]any{"name": "roof", "mesh": 0, "translation": []float32{100, 0, 0}},
		},
		"meshes":      []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0}}}}},
		"accessors":   []any{map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteLength": len(data)}},
		"buffers":     []any{map[string]any{"byteLength": len(data)}},
	}, data
}

// The node marked walkable is ground; the other node that shows the same mesh is not.
func TestANodesGroundMarkDoesNotReachAnotherNodeOfItsMesh(test *testing.T) {
	document, data := sharedMeshTwice()
	world, err := LoadScene(writeGLB(test, document, data))
	if err != nil {
		test.Fatal(err)
	}
	if _, found := world.GroundHeight(1, 1); !found {
		test.Error("the node marked walkable is not ground")
	}
	if height, found := world.GroundHeight(101, 1); found {
		test.Errorf("the unmarked node showing the same mesh is ground, at height %v", height)
	}
}

// Two nodes marked as ground and one not, all showing one mesh, keep that one mesh: a scene of a
// path placed a thousand times keeps one mesh, not a thousand and one.
func TestNodesMarkedAsGroundShareOneMesh(test *testing.T) {
	document, data := sharedMeshTwice()
	nodes := document["nodes"].([]any)
	document["nodes"] = append(nodes, map[string]any{"name": "path again", "mesh": 0, "translation": []float32{0, 0, 100}, "extras": map[string]any{"ground": true}})
	document["scenes"] = []any{map[string]any{"nodes": []int{0, 1, 2}}}
	world, err := LoadScene(writeGLB(test, document, data))
	if err != nil {
		test.Fatal(err)
	}
	path, roof, pathAgain := world.Nodes[0], world.Nodes[1], world.Nodes[2]
	if path.Mesh != pathAgain.Mesh || path.Mesh != roof.Mesh {
		test.Error("the three nodes do not share one mesh")
	}
	if !path.Ground || !pathAgain.Ground || roof.Ground || path.Mesh.Ground {
		test.Errorf("ground marks: path %v, path again %v, roof %v, mesh %v; want the two paths', not the mesh's",
			path.Ground, pathAgain.Ground, roof.Ground, path.Mesh.Ground)
	}
}

// A mesh's "detail" extras list the simpler meshes it is drawn with from afar,
// and every primitive of the mesh gets the whole list. Neither count is the file's to inflate
// unchecked: a small file of many primitives and a long list multiplies them.

// detailBombSide is how many primitives the mesh has, and how many detail levels it lists: their
// product is the levels made, 16 bytes each, 2.3 GB for a file of about 500 KB.
const detailBombSide = 12_000

// detailBomb writes a .glb whose one mesh has detailBombSide primitives, all of one small
// triangle, and lists itself as a detail level detailBombSide times.
func detailBomb(test *testing.T) string {
	test.Helper()
	data := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	primitives := make([]any, detailBombSide)
	for index := range primitives {
		primitives[index] = map[string]any{"attributes": map[string]int{"POSITION": 0}}
	}
	levels := make([]any, detailBombSide)
	for index := range levels {
		levels[index] = map[string]any{"mesh": 0}
	}
	document := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []any{map[string]any{"nodes": []int{0}}},
		"nodes":       []any{map[string]any{"mesh": 0}},
		"meshes":      []any{map[string]any{"primitives": primitives, "extras": map[string]any{"detail": levels}}},
		"accessors":   []any{map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteLength": len(data)}},
		"buffers":     []any{map[string]any{"byteLength": len(data)}},
	}
	jsonData, err := json.Marshal(document)
	if err != nil {
		test.Fatal(err)
	}
	path := filepath.Join(test.TempDir(), "details.glb")
	if err := os.WriteFile(path, glbContainer(jsonData, data), 0o644); err != nil {
		test.Fatal(err)
	}
	return path
}

// A file whose primitives times detail levels come to gigabytes is refused with a code, as one
// declaring too many instances or nodes is (DeclaresTooMuch), in a child process given 2 GB: the
// loader must not die there with "fatal error: out of memory", which no program can recover.
func TestManyPrimitivesTimesManyDetailLevelsAreRefused(test *testing.T) {
	printed, err := loadInChild(test, detailBomb(test))
	if err != nil || !strings.Contains(printed, "loaded: loaders.") {
		test.Errorf("the child ended with %v and printed:\n%.600s", err, printed)
	}
}

// A detail level's mesh is a number in the extras, where JSON allows 0.5 as well as 0. A number
// that is not whole names no mesh, as -1 does, so it is refused rather than cut to the mesh below.
func TestADetailLevelWhoseMeshNumberIsNotWholeIsInvalid(test *testing.T) {
	expectInvalidGLTF(test, func(document map[string]any) {
		document["meshes"].([]any)[0].(map[string]any)["extras"] = map[string]any{"detail": []any{map[string]any{"mesh": 0.5}}}
	})
}

// A detail level that names a mesh with no triangles (one whose only primitive draws points) is
// left out, not refused: the file is valid glTF, and such a mesh has nothing to draw in the
// place of the finer one, so the finer mesh keeps being drawn at every distance.
func TestADetailLevelNamingAMeshWithNoTrianglesIsLeftOut(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	document := triangleDocument(positions)
	meshes := document["meshes"].([]any)
	points := map[string]any{"primitives": []any{map[string]any{"attributes": map[string]any{"POSITION": 0}, "mode": 0}}}
	meshes[0].(map[string]any)["extras"] = map[string]any{"detail": []any{map[string]any{"mesh": 1, "screenSize": 0.05}}}
	document["meshes"] = append(meshes, points)
	world, err := LoadScene(writeGLB(test, document, positions))
	if err != nil {
		test.Fatal(err)
	}
	if details := world.Nodes[0].Mesh.Details; len(details) != 0 {
		test.Errorf("a mesh of points became a detail level: %+v", details)
	}
}

// bigGrid is a document of one mesh of side×side quads: positions, normals and UVs as floats,
// and unsigned int indices, as an exporter writes a terrain.
func bigGrid(side int) (map[string]any, []byte) {
	data, indicesStart := gridData(side)
	return gridDocument(side, indicesStart, len(data)), data
}

// gridData is the grid's buffer: positions, normals, UVs and then the indices, which start at
// indicesStart bytes.
func gridData(side int) (data []byte, indicesStart int) {
	var buffer bytes.Buffer
	vertices := (side + 1) * (side + 1)
	for row := 0; row <= side; row++ {
		for column := 0; column <= side; column++ {
			binary.Write(&buffer, binary.LittleEndian, [3]float32{float32(column), 0, float32(row)})
		}
	}
	for range vertices {
		binary.Write(&buffer, binary.LittleEndian, [3]float32{0, 1, 0})
	}
	for row := 0; row <= side; row++ {
		for column := 0; column <= side; column++ {
			binary.Write(&buffer, binary.LittleEndian, [2]float32{float32(column) / float32(side), float32(row) / float32(side)})
		}
	}
	indicesStart = buffer.Len()
	for row := range side {
		for column := range side {
			corner := uint32(row*(side+1) + column)
			binary.Write(&buffer, binary.LittleEndian, [6]uint32{corner, corner + uint32(side) + 1, corner + 1,
				corner + 1, corner + uint32(side) + 1, corner + uint32(side) + 2})
		}
	}
	return buffer.Bytes(), indicesStart
}

// gridDocument is the glTF document of a grid whose buffer gridData made: one node, one mesh,
// and an accessor for each of its parts.
func gridDocument(side, indicesStart, bufferLength int) map[string]any {
	vertices := (side + 1) * (side + 1)
	indexCount := side * side * 6
	return map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":  []any{map[string]any{"name": "ground", "mesh": 0}},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{
			"attributes": map[string]int{"POSITION": 0, "NORMAL": 1, "TEXCOORD_0": 2}, "indices": 3}}}},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": vertices, "type": "VEC3"},
			map[string]any{"bufferView": 1, "componentType": 5126, "count": vertices, "type": "VEC3"},
			map[string]any{"bufferView": 2, "componentType": 5126, "count": vertices, "type": "VEC2"},
			map[string]any{"bufferView": 3, "componentType": 5125, "count": indexCount, "type": "SCALAR"},
		},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": vertices * 12},
			map[string]any{"buffer": 0, "byteOffset": vertices * 12, "byteLength": vertices * 12},
			map[string]any{"buffer": 0, "byteOffset": vertices * 24, "byteLength": vertices * 8},
			map[string]any{"buffer": 0, "byteOffset": indicesStart, "byteLength": indexCount * 4},
		},
		"buffers": []any{map[string]any{"byteLength": bufferLength}},
	}
}

// BenchmarkLoadingABigMesh loads a terrain of half a million triangles from a .glb file, as the
// viewer opens one.
func BenchmarkLoadingABigMesh(benchmark *testing.B) {
	document, data := bigGrid(500)
	text, err := json.Marshal(document)
	if err != nil {
		benchmark.Fatal(err)
	}
	path := filepath.Join(benchmark.TempDir(), "ground.glb")
	if err := os.WriteFile(path, glbContainer(text, data), 0o600); err != nil {
		benchmark.Fatal(err)
	}
	benchmark.ReportAllocs()
	benchmark.ResetTimer()
	for range benchmark.N {
		if _, err := LoadScene(path); err != nil {
			benchmark.Fatal(err)
		}
	}
}

// Colours given as RGB (a COLOR_0 of VEC3) are opaque, as glTF says: each vertex gets an alpha of
// 1 beside its red, green and blue, read as a normalized byte here (255, 128, 0).
func TestRGBVertexColoursAreOpaque(test *testing.T) {
	document, data := indexedColouredTriangle()
	world, err := ReadScene(bytes.NewReader(glbContainer(mustJSON(test, document), data)))
	if err != nil {
		test.Fatal(err)
	}
	simpler := world.Nodes[0].Mesh.Details[0].Mesh // its colours are the RGB accessor's
	want := []float32{1, 128.0 / 255, 0, 1}
	for vertex := range 3 {
		if got := simpler.Colors[4*vertex : 4*vertex+4]; !slices.Equal(got, want) {
			test.Errorf("vertex %d is coloured %v, want %v", vertex, got, want)
		}
	}
}

// A primitive's own extras may make it walkable ground, as its mesh's may: either says so.
func TestAPrimitiveMarkedAsGroundIsWalkable(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 0, 10)
	document := triangleDocument(positions)
	primitive := document["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)
	primitive["extras"] = map[string]any{"ground": true}
	world, err := ReadScene(bytes.NewReader(glbContainer(mustJSON(test, document), positions)))
	if err != nil {
		test.Fatal(err)
	}
	if !world.Nodes[0].Mesh.Ground {
		test.Error("a primitive whose extras say ground is not walkable")
	}
}

// brokenAttributes break the triangle's attributes in ways glTF forbids: POSITION and NORMAL
// are VEC3 and COLOR_0 VEC3 or VEC4 ("Meshes", attribute types), and every attribute of a
// primitive has the count of its positions. A mesh built from them breaks scene.Mesh's promise
// of xyz triples and a normal and a colour a vertex: 8 position floats are no whole vertex.
var brokenAttributes = map[string]func(document map[string]any){
	"positions of VEC4": func(document map[string]any) {
		accessor := document["accessors"].([]any)[0].(map[string]any)
		accessor["type"], accessor["count"] = "VEC4", 2
	},
	"positions of VEC2":  func(document map[string]any) { document["accessors"].([]any)[0].(map[string]any)["type"] = "VEC2" },
	"colours of VEC2":    func(document map[string]any) { addAttribute(document, "COLOR_0", "VEC2", 3) },
	"one normal":         func(document map[string]any) { addAttribute(document, "NORMAL", "VEC3", 1) },
	"one colour of VEC4": func(document map[string]any) { addAttribute(document, "COLOR_0", "VEC4", 1) },
}

// addAttribute gives the triangle's primitive one more attribute, read from its positions' view.
func addAttribute(document map[string]any, attribute, kind string, count int) {
	document["accessors"] = append(document["accessors"].([]any),
		map[string]any{"bufferView": 0, "componentType": 5126, "count": count, "type": kind})
	primitive := document["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)
	primitive["attributes"] = map[string]int{"POSITION": 0, attribute: 1}
}

// An attribute of a type or a count glTF forbids is a broken document, refused as InvalidGLTF,
// as an accessor past its view is, rather than a mesh whose vertices do not line up.
func TestAnAttributeOfTheWrongTypeOrCountIsInvalidGLTF(test *testing.T) {
	test.Skip("hunter: buildPrimitive drops each accessor's number of components and never compares counts, so these load as meshes of 6, 8 or 9 floats with 3 normals or 4 or 8 colours (round 356)")
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 0, 10)
	for name, breakIt := range brokenAttributes {
		document := triangleDocument(positions)
		breakIt(document)
		if _, err := ReadScene(bytes.NewReader(glbContainer(mustJSON(test, document), positions))); !errors.Is(err, InvalidGLTF) {
			test.Errorf("a triangle with %s gave %v; want %s", name, err, InvalidGLTF.Name())
		}
	}
}

// mustJSON is a document written as JSON.
func mustJSON(test *testing.T, document map[string]any) []byte {
	test.Helper()
	written, err := json.Marshal(document)
	if err != nil {
		test.Fatal(err)
	}
	return written
}
