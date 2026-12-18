package gltf

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// writeGLB packs a glTF JSON document and a binary buffer into a .glb file.
func writeGLB(test *testing.T, document map[string]any, binaryData []byte) string {
	test.Helper()
	jsonData, err := json.Marshal(document)
	if err != nil {
		test.Fatal(err)
	}
	path := filepath.Join(test.TempDir(), "test.glb")
	if err := os.WriteFile(path, glbContainer(jsonData, binaryData), 0o644); err != nil {
		test.Fatal(err)
	}
	return path
}

// glbContainer wraps a JSON document and a binary chunk in a .glb's container, each padded to
// four bytes as the format asks.
func glbContainer(jsonData, binaryData []byte) []byte {
	jsonData, binaryData = slices.Clone(jsonData), slices.Clone(binaryData)
	for len(jsonData)%4 != 0 {
		jsonData = append(jsonData, ' ')
	}
	for len(binaryData)%4 != 0 {
		binaryData = append(binaryData, 0)
	}
	var container bytes.Buffer
	total := 12 + 8 + len(jsonData) + 8 + len(binaryData)
	binary.Write(&container, binary.LittleEndian, []uint32{glbMagic, 2, uint32(total)})
	binary.Write(&container, binary.LittleEndian, []uint32{uint32(len(jsonData)), glbJSONChunk})
	container.Write(jsonData)
	binary.Write(&container, binary.LittleEndian, []uint32{uint32(len(binaryData)), glbBinaryChunk})
	container.Write(binaryData)
	return container.Bytes()
}

func littleEndianFloats(values ...float32) []byte {
	var encoded bytes.Buffer
	binary.Write(&encoded, binary.LittleEndian, values)
	return encoded.Bytes()
}

func totalLength(parts ...[]byte) int {
	length := 0
	for _, part := range parts {
		length += len(part)
	}
	return length
}

// A file with a ground node, an instanced node and the renderer's extras is read into a scene
// with each: the mesh, its unlit material, the instances, the environment and the ground heights.
func TestAFileIsReadWithItsGroundInstancesAndExtras(test *testing.T) {
	loaded, err := LoadScene(groundAndTreesFile(test))
	if err != nil {
		test.Fatal(err)
	}
	if len(loaded.Nodes) != 2 || loaded.Nodes[0].Mesh == nil {
		test.Fatalf("unexpected nodes: %+v", loaded.Nodes)
	}
	terrain := loaded.Nodes[0].Mesh
	if len(terrain.Indices) != 3 || len(terrain.Colors) != 12 || math.Abs(float64(terrain.Colors[0]-1)) > 1e-6 {
		test.Fatalf("mesh not read correctly: %+v", terrain)
	}
	if terrain.Material == nil || terrain.Material.Kind != scene.UnlitKind || !terrain.Material.Transparent {
		test.Fatalf("material not read: %+v", terrain.Material)
	}
	trees := loaded.Nodes[1].Instances
	if trees == nil || len(trees.Transforms) != 2 || trees.Transforms[1][12] != 2 {
		test.Fatalf("instances not read: %+v", trees)
	}
	if loaded.Environment.VerticalScale != 2 || loaded.Environment.Wind.Strength != 0.5 {
		test.Fatalf("environment not read: %+v", loaded.Environment)
	}
	// ground height inside the triangle (the instanced node is not ground)
	height, found := loaded.GroundHeight(1, 5)
	if !found || math.Abs(float64(height-5)) > 1e-4 {
		test.Fatalf("ground height = %v %v, want 5", height, found)
	}
	if _, found := loaded.GroundHeight(9, 9); found {
		test.Fatal("point outside the triangle should have no ground")
	}
}

// groundAndTreesFile writes a GLB of one coloured triangle drawn twice: as the ground ("terrain",
// in an unlit, translucent material) and as two instances ("trees"), with a vertical scale and a
// wind in the scene's extras. It returns the file's path.
func groundAndTreesFile(test *testing.T) string {
	// triangle on the XZ plane rising to y=10 at the far corner
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	colors := []byte{255, 0, 0, 255, 0, 255, 0, 255, 0, 0, 255, 255}
	indices := []byte{0, 0, 1, 0, 2, 0, 0, 0} // uint16 indices + padding
	translations := littleEndianFloats(1, 0, 0, 2, 0, 0)
	binaryData := slices.Concat(positions, colors, indices, translations)
	document := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0, 1}, "extras": map[string]any{"environment": map[string]any{"verticalScale": 2, "wind": map[string]any{"strength": 0.5}}}}},
		"nodes": []any{
			map[string]any{"name": "terrain", "mesh": 0, "extras": map[string]any{"ground": true}},
			map[string]any{"name": "trees", "mesh": 0, "extensions": map[string]any{"EXT_mesh_gpu_instancing": map[string]any{"attributes": map[string]int{"TRANSLATION": 3}}}},
		},
		"meshes":    []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0, "COLOR_0": 1}, "indices": 2, "material": 0}}}},
		"materials": []any{map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorFactor": []float32{1, 1, 1, 0.5}}, "alphaMode": "BLEND", "extras": map[string]any{"kind": "unlit"}}},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"},
			map[string]any{"bufferView": 1, "componentType": 5121, "normalized": true, "count": 3, "type": "VEC4"},
			map[string]any{"bufferView": 2, "componentType": 5123, "count": 3, "type": "SCALAR"},
			map[string]any{"bufferView": 3, "componentType": 5126, "count": 2, "type": "VEC3"},
		},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": len(positions)},
			map[string]any{"buffer": 0, "byteOffset": totalLength(positions), "byteLength": len(colors)},
			map[string]any{"buffer": 0, "byteOffset": totalLength(positions, colors), "byteLength": 6},
			map[string]any{"buffer": 0, "byteOffset": totalLength(positions, colors, indices), "byteLength": len(translations)},
		},
		"buffers": []any{map[string]any{"byteLength": len(binaryData)}},
	}
	return writeGLB(test, document, binaryData)
}

func TestASceneIsReadFromTheBytesOfAGLB(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	document := triangleDocument(positions)
	content, err := os.ReadFile(writeGLB(test, document, positions))
	if err != nil {
		test.Fatal(err)
	}
	loaded, err := ReadScene(bytes.NewReader(content))
	if err != nil {
		test.Fatal(err)
	}
	if len(loaded.Nodes) != 1 || loaded.Nodes[0].Name != "triangle" || loaded.Nodes[0].Mesh.VertexCount() != 3 {
		test.Fatalf("nodes = %+v, want the triangle", loaded.Nodes)
	}
	if _, err := ReadScene(strings.NewReader("{}")); err == nil {
		test.Fatal("a JSON glTF was taken for a .glb")
	}
}

// A file that requires only extensions the loader reads (EXT_mesh_gpu_instancing) loads.
func TestAFileRequiringAKnownExtensionLoads(test *testing.T) {
	document, data := maskedTriangle()
	document["extensionsUsed"] = []string{"EXT_mesh_gpu_instancing"}
	document["extensionsRequired"] = []string{"EXT_mesh_gpu_instancing"}
	if _, err := LoadScene(writeGLB(test, document, data)); err != nil {
		test.Errorf("a file requiring instancing was refused: %v", err)
	}
}

// A .glb whose chunk says it is longer than the file is invalid glTF on every machine: on a 32-bit
// one (GOARCH=386, a 32-bit ARM board) the length read as an int is negative, passes the check
// that it fits and cuts the content backwards, a panic.
func TestAChunkLongerThanTheFileIsInvalidGLTFOnEveryMachine(test *testing.T) {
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

// triangleDocument is a valid one-triangle .glb document; each case below breaks one part of it.
func triangleDocument(positions []byte) map[string]any {
	return map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []any{map[string]any{"nodes": []int{0}}},
		"nodes":       []any{map[string]any{"name": "triangle", "mesh": 0}},
		"meshes":      []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0}}}}},
		"accessors":   []any{map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": len(positions)}},
		"buffers":     []any{map[string]any{"byteLength": len(positions)}},
	}
}

// readBrokenScene reads a document from the bytes of a .glb, turning a panic into an error so a
// broken case fails its test instead of stopping the whole suite.
func readBrokenScene(test *testing.T, document map[string]any, positions []byte) (err error) {
	test.Helper()
	content, readError := os.ReadFile(writeGLB(test, document, positions))
	if readError != nil {
		test.Fatal(readError)
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panic: %v", recovered)
		}
	}()
	_, err = ReadScene(bytes.NewReader(content))
	return err
}

func expectInvalidGLTF(test *testing.T, breakDocument func(document map[string]any)) {
	test.Helper()
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	document := triangleDocument(positions)
	breakDocument(document)
	if err := readBrokenScene(test, document, positions); !errors.Is(err, InvalidGLTF) {
		test.Fatalf("%v, not %s", err, InvalidGLTF.Name())
	}
}

// numbersNamingNothing set a number that names a part of the file (a scene, a node's mesh, a
// primitive's material, a detail level, a buffer view's buffer) to one that names none.
var numbersNamingNothing = map[string]func(document map[string]any, number float64){
	"the scene": func(document map[string]any, number float64) { document["scene"] = number },
	"a node's mesh": func(document map[string]any, number float64) {
		document["nodes"].([]any)[0].(map[string]any)["mesh"] = number
	},
	"a primitive's material": func(document map[string]any, number float64) {
		document["materials"] = []any{map[string]any{"name": "stone"}}
		primitive := document["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)
		primitive["material"] = number
	},
	"a detail level's mesh": func(document map[string]any, number float64) {
		document["meshes"].([]any)[0].(map[string]any)["extras"] = map[string]any{"detail": []any{map[string]any{"mesh": number}}}
	},
	"a buffer view's buffer": func(document map[string]any, number float64) {
		document["bufferViews"].([]any)[0].(map[string]any)["buffer"] = number
	},
}

// glTF says every number naming a part names one that exists, and the loader keeps it alike for
// all of them: -1, a number past the last, one too large for an int or one that is not whole is
// refused as invalid-gltf, never read as if the number were not there or cut to the part below,
// and never a panic.
func TestANumberThatNamesNoPartIsRefused(test *testing.T) {
	for name, setNumber := range numbersNamingNothing {
		for _, number := range []float64{-1, 5, 0.5, 1e300} {
			positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
			document := triangleDocument(positions)
			setNumber(document, number)
			if err := readBrokenScene(test, document, positions); !errors.Is(err, InvalidGLTF) {
				test.Errorf("%v as %s: %v, want %s", number, name, err, InvalidGLTF.Name())
			}
		}
	}
}

// The island read from embedded bytes (ReadScene, lesson 6's embed program) brings what the file
// opened by its path does: the label, the wind, the walkable ground and the lamp.
func TestTheTutorialsIslandReadFromBytesIsTheIslandLoadedFromItsPath(test *testing.T) {
	islandFile, err := os.ReadFile(tutorialIslandPath)
	if err != nil {
		test.Fatal(err)
	}
	loaded, err := LoadScene(tutorialIslandPath)
	if err != nil {
		test.Fatal(err)
	}
	read, err := ReadScene(bytes.NewReader(islandFile))
	if err != nil {
		test.Fatal(err)
	}
	if len(read.Overlay.Labels) != len(loaded.Overlay.Labels) || read.Overlay.Labels[0].Text != loaded.Overlay.Labels[0].Text {
		test.Errorf("read from bytes the labels are %+v; from the path %+v", read.Overlay.Labels, loaded.Overlay.Labels)
	}
	if read.Environment.Wind != loaded.Environment.Wind {
		test.Errorf("read from bytes the wind is %+v; from the path %+v", read.Environment.Wind, loaded.Environment.Wind)
	}
	readHeight, readOnGround := read.GroundHeight(0, 0)
	loadedHeight, loadedOnGround := loaded.GroundHeight(0, 0)
	if readHeight != loadedHeight || readOnGround != loadedOnGround {
		test.Errorf("read from bytes the ground is %v (%v); from the path %v (%v)", readHeight, readOnGround, loadedHeight, loadedOnGround)
	}
	if findIslandNode(read.Nodes, "lamp") == nil {
		test.Error("read from bytes the island has no lamp")
	}
}

// mostBytesPerFuzzedFile is how much a fuzzed file may make the loader allocate: the memory
// allowance's floor (256 MiB) for a small file, and room for the decoding around it. More is a
// file that slipped past the allowance.
const mostBytesPerFuzzedFile = 320 << 20

// fuzzSeeds are documents of the tests, each as JSON and its binary chunk: a masked triangle, one
// quantized and required, one textured with an embedded picture, one instanced, one indexed with
// interleaved colours, one whose extras dress the scene, and one whose primitives share an
// accessor of zeros that no buffer view holds, its count a number the fuzzer can grow. A fuzzer that flips bytes seldom
// writes a whole key, so between them they name every part of a file whose reading can go wrong.
func fuzzSeeds(f *testing.F) [][2][]byte {
	f.Helper()
	var seeds [][2][]byte
	add := func(document map[string]any, data []byte) {
		text, err := json.Marshal(document)
		if err != nil {
			f.Fatal(err)
		}
		seeds = append(seeds, [2][]byte{text, data})
	}
	add(maskedTriangle())
	required, data := maskedTriangle()
	required["extensionsRequired"] = []string{"KHR_mesh_quantization", "KHR_texture_transform"}
	add(required, data)
	add(quantizedTriangle(f))
	add(transformedTexturedTriangle(f))
	instanced, data := maskedTriangle()
	instanced["nodes"] = []any{map[string]any{"mesh": 0, "extensions": map[string]any{"EXT_mesh_gpu_instancing": map[string]any{
		"attributes": map[string]int{"TRANSLATION": 0}}}}}
	add(instanced, data)
	add(indexedColouredTriangle())
	add(dressedScene())
	add(primitivesSharingZeros())
	return seeds
}

// transformedTexturedTriangle is the textured triangle with a real PNG, so that its sampler is
// read: in its binary chunk for its first material, with a texture transform, and as a data URI
// for its second.
func transformedTexturedTriangle(test testing.TB) (map[string]any, []byte) {
	positions, uvs := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1), littleEndianFloats(0, 0, 1, 0, 0, 1)
	picture := twoPixelPNG(test)
	document := texturedTriangle(uvs, positions, map[string]any{"bufferView": 2, "mimeType": "image/png"})
	document["bufferViews"].([]any)[2].(map[string]any)["byteLength"] = len(picture)
	data := slices.Concat(positions, uvs, picture)
	document["buffers"] = []any{map[string]any{"byteLength": len(data)}}
	document["extensionsUsed"] = []string{"KHR_texture_transform"}
	transform := map[string]any{"offset": []float32{0.5, 0}, "rotation": 1, "scale": []float32{2, 2}}
	transformed := map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 0,
		"extensions": map[string]any{"KHR_texture_transform": transform}}}}
	plain := map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 1}}}
	document["materials"] = []any{transformed, plain}
	document["textures"] = append(document["textures"].([]any), map[string]any{"source": 1})
	document["images"] = append(document["images"].([]any),
		map[string]any{"uri": "data:image/png;base64," + base64.StdEncoding.EncodeToString(picture)})
	return document, data
}

// indexedColouredTriangle is a triangle drawn by indices, its positions and its colours (normalized
// unsigned bytes, RGBA and, on its simpler level of detail, RGB) interleaved in one strided view,
// with a built-in texture named in its material's extras and a label on its node.
func indexedColouredTriangle() (map[string]any, []byte) {
	var data []byte
	for _, position := range [][]float32{{0, 0, 0}, {1, 0, 0}, {0, 0, 1}} {
		data = append(append(data, littleEndianFloats(position...)...), 255, 128, 0, 255)
	}
	data = append(data, 0, 0, 1, 0, 2, 0, 0, 0) // three unsigned short indices, padded to four bytes
	primitive := map[string]any{"attributes": map[string]int{"POSITION": 0, "COLOR_0": 1}, "indices": 2, "material": 0}
	return map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":  []any{map[string]any{"name": "marker", "mesh": 0, "extras": map[string]any{"label": "Market", "icon": "pin", "pinned": 1}}},
		"meshes": []any{
			map[string]any{"primitives": []any{primitive}, "extras": map[string]any{"detail": []any{map[string]any{"mesh": 1, "screenSize": 0.1}}}},
			map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0, "COLOR_0": 3}, "indices": 2}},
				"extras": map[string]any{"ground": true}},
		},
		"materials": []any{map[string]any{"extras": map[string]any{"kind": "glow", "texture": "cobbles", "textureScale": 2, "sway": 0.5}}},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"},
			map[string]any{"bufferView": 0, "byteOffset": 12, "componentType": 5121, "normalized": true, "count": 3, "type": "VEC4"},
			map[string]any{"bufferView": 1, "componentType": 5123, "count": 3, "type": "SCALAR"},
			map[string]any{"bufferView": 0, "byteOffset": 12, "componentType": 5121, "normalized": true, "count": 3, "type": "VEC3"},
		},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteLength": 48, "byteStride": 16},
			map[string]any{"buffer": 0, "byteOffset": 48, "byteLength": 6},
		},
		"buffers": []any{map[string]any{"byteLength": len(data)}},
	}, data
}

// dressedScene is the masked triangle, one corner moved by a sparse substitute, in a scene whose
// extras set its sun, fog, snow and wind, a sky with stars, a moon, clouds and a constellation,
// and an accessor of two heights that no part of the file names.
func dressedScene() (map[string]any, []byte) {
	document, positions := maskedTriangle()
	heights, moved := littleEndianFloats(0.5, -0.5), littleEndianFloats(0, 1, 1)
	data := slices.Concat(positions, heights, []byte{2, 0, 0, 0}, moved)
	document["accessors"].([]any)[0].(map[string]any)["sparse"] = map[string]any{"count": 1,
		"indices": map[string]any{"bufferView": 2, "componentType": 5121}, "values": map[string]any{"bufferView": 3}}
	document["accessors"] = append(document["accessors"].([]any),
		map[string]any{"bufferView": 1, "componentType": 5126, "count": 2, "type": "SCALAR"})
	document["bufferViews"] = append(document["bufferViews"].([]any),
		map[string]any{"buffer": 0, "byteOffset": len(positions), "byteLength": len(heights)},
		map[string]any{"buffer": 0, "byteOffset": len(positions) + len(heights), "byteLength": 1},
		map[string]any{"buffer": 0, "byteOffset": len(positions) + len(heights) + 4, "byteLength": len(moved)})
	document["buffers"] = []any{map[string]any{"byteLength": len(data)}}
	sky := map[string]any{
		"nightZenith": []float32{0, 0, 0.1}, "stars": map[string]any{"density": 0.5, "twinkle": 1},
		"moon":   map[string]any{"direction": []float32{0, 1, 0}, "size": 2, "phase": 0.5},
		"clouds": map[string]any{"coverage": 0.4, "color": []float32{1, 1, 1}},
		"constellations": []any{map[string]any{"name": "Kite", "stars": []any{[]float32{0, 1, 0}, []float32{1, 1, 0}},
			"lines": []any{[]int{0, 1}}}},
	}
	document["scenes"].([]any)[0].(map[string]any)["extras"] = map[string]any{"environment": map[string]any{
		"sunDirection": []float32{0, 1, 1}, "ambient": 0.3, "fog": map[string]any{"near": 10, "far": 100},
		"snow": map[string]any{"level": 5}, "wind": map[string]any{"strength": 2}, "sky": sky,
	}}
	return document, data
}

// primitivesSharingZeros is a mesh of two primitives drawn from one accessor of zero positions,
// stored nowhere, and indices that are zeros too: what a file declares, not what it holds,
// decides how much the loader makes of it.
func primitivesSharingZeros() (map[string]any, []byte) {
	document, data := maskedTriangle()
	document["accessors"] = append(document["accessors"].([]any),
		map[string]any{"componentType": 5126, "count": 3, "type": "VEC3"},
		map[string]any{"componentType": 5125, "count": 3, "type": "SCALAR"})
	shared := map[string]any{"attributes": map[string]int{"POSITION": 1}, "indices": 2}
	document["meshes"] = []any{map[string]any{"primitives": []any{shared, shared}}}
	return document, data
}

// FuzzReadingAGLB reads any .glb a stranger might hand in, as a scene and as a model: neither may
// panic, hang, or allocate past what the memory allowance lets the file have. The fuzzer changes
// the JSON and the binary chunk; the container around them is kept whole, so the reader's work
// goes past the header.
func FuzzReadingAGLB(f *testing.F) {
	for _, seed := range fuzzSeeds(f) {
		f.Add(seed[0], seed[1])
	}
	f.Fuzz(func(test *testing.T, document, data []byte) {
		content := glbContainer(document, data)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		ReadScene(bytes.NewReader(content)) // an error is a refusal, which is what a broken file should get
		file := &gltfFile{content: gltfContent{memory: memoryAllowance{fileBytes: int64(len(content))}}}
		if file.content.parseGLBContainer(content) == nil && file.content.loadBuffers() == nil {
			file.buildModel() // as LoadModel does, from the same content; an error is a refusal
		}
		runtime.ReadMemStats(&after)
		if allocated := after.TotalAlloc - before.TotalAlloc; allocated > mostBytesPerFuzzedFile {
			test.Errorf("a file of %d bytes made the loader allocate %d MiB", len(content), allocated>>20)
		}
	})
}

// deepParts are what a .glb's JSON names to reach the loader's deeper paths, each with the path
// it reaches: a fuzzer that only flips bytes seldom writes a whole key the seeds lack.
var deepParts = map[string]string{
	`"indices"`:               "readIndices",
	`"normalized"`:            "normalizeUnsigned and normalizeSigned",
	`"COLOR_0"`:               "readVertexColors",
	`"samplers"`:              "applySampler",
	`"byteStride"`:            "packedValues",
	`"KHR_texture_transform"`: "the transform's apply",
	`"extras"`:                "applyEnvironment, applySky and the other extras",
}

// The fuzz test's seeds are what the fuzzer starts from, so they must be read whole, and between
// them name every part of a file whose reading can go wrong. Seeded so, two million runs of
// FuzzReadingAGLB covered 44% of the package's statements against the tests' 86%: the textured
// seed is refused at its picture ("AAAA" is no PNG), so its sampler is never read, and no seed
// has indices, normalized attributes, vertex colours, strides or extras.
func TestTheGLBFuzzSeedsAreReadAndReachEveryPart(test *testing.T) {
	var named strings.Builder
	for index, seed := range fuzzSeeds(&testing.F{}) {
		if _, err := ReadScene(bytes.NewReader(glbContainer(seed[0], seed[1]))); err != nil {
			test.Errorf("seed %d is refused: %v", index, err)
		}
		named.Write(seed[0])
	}
	for part, reaches := range deepParts {
		if !strings.Contains(named.String(), part) {
			test.Errorf("no seed names %s, so the fuzzer seldom reaches %s", part, reaches)
		}
	}
}

// tutorialIslandPath is the file lesson 6 of the tutorial opens: a small island made the way an
// exporter would, with the renderer's extras.
const tutorialIslandPath = "../docs/3-the-quest/island.glb"

var updateTutorialIsland = flag.Bool("update-island", false, "write lesson 6's island.glb again")

// islandHillSide is how many cells the island's hill has along each side; islandHillHeight is its
// height in the middle, in metres. They are lesson 1's hill, coarser, so the file stays small.
const (
	islandHillSide   = 24
	islandHillHeight = 4
)

// islandMesh is a mesh's positions and indices, before they are packed into the buffer.
type islandMesh struct {
	positions []float32
	indices   []uint16
}

// islandHill is lesson 1's round hill, side × side cells across 60 metres.
func islandHill() islandMesh {
	var hill islandMesh
	half, cell := float64(islandHillSide)/2, 60.0/islandHillSide
	for row := 0; row <= islandHillSide; row++ {
		for column := 0; column <= islandHillSide; column++ {
			x, z := (float64(column)-half)*cell, (float64(row)-half)*cell
			distance := math.Hypot(x, z) / 30
			y := islandHillHeight * math.Cos(math.Min(distance, 1.3)*math.Pi/2)
			hill.positions = append(hill.positions, float32(x), float32(y), float32(z))
		}
	}
	for row := range islandHillSide {
		for column := range islandHillSide {
			corner := uint16(row*(islandHillSide+1) + column)
			below := corner + islandHillSide + 1
			hill.indices = append(hill.indices, corner, below, corner+1, corner+1, below, below+1)
		}
	}
	return hill
}

// islandBox is lesson 1's box: standing on the origin, each face with vertices of its own.
func islandBox(width, height, depth float32) islandMesh {
	var box islandMesh
	x, z := width/2, depth/2
	corners := [8][3]float32{
		{-x, 0, -z}, {x, 0, -z}, {x, 0, z}, {-x, 0, z},
		{-x, height, -z}, {x, height, -z}, {x, height, z}, {-x, height, z},
	}
	faces := [6][4]int{{0, 1, 2, 3}, {7, 6, 5, 4}, {3, 2, 6, 7}, {1, 0, 4, 5}, {2, 1, 5, 6}, {0, 3, 7, 4}}
	for _, face := range faces {
		first := uint16(len(box.positions) / 3)
		for _, corner := range face {
			box.positions = append(box.positions, corners[corner][:]...)
		}
		box.indices = append(box.indices, first, first+1, first+2, first, first+2, first+3)
	}
	return box
}

// islandFile is lesson 6's island.glb: the hill (walkable, in grass), the tower with its label, its
// glowing lamp, and the sea and the wind in the scene's extras. The renderer works out the normals.
func islandFile(test *testing.T) []byte {
	test.Helper()
	var parts islandParts
	parts.add(test, islandHill(), 0)
	parts.add(test, islandBox(2, 8, 2), 1)
	parts.add(test, islandBox(3, 0.5, 0.5), 2)
	text, err := json.Marshal(islandDocument(&parts))
	if err != nil {
		test.Fatal(err)
	}
	return glbContainer(text, parts.buffer.Bytes())
}

// islandParts are the island's meshes as a glTF file holds them: their bytes in one buffer, and the
// views, accessors and meshes that point into it.
type islandParts struct {
	buffer                         bytes.Buffer
	bufferViews, accessors, meshes []any
}

// add writes a mesh's positions and indices into the buffer, each in a view of its own with an
// accessor, and the mesh in the given material.
func (parts *islandParts) add(test *testing.T, mesh islandMesh, material int) {
	minimum, maximum := positionBounds(mesh.positions)
	parts.bufferViews = append(parts.bufferViews, map[string]any{"buffer": 0, "byteOffset": parts.buffer.Len(), "byteLength": len(mesh.positions) * 4})
	if err := binary.Write(&parts.buffer, binary.LittleEndian, mesh.positions); err != nil {
		test.Fatal(err)
	}
	parts.bufferViews = append(parts.bufferViews, map[string]any{"buffer": 0, "byteOffset": parts.buffer.Len(), "byteLength": len(mesh.indices) * 2})
	if err := binary.Write(&parts.buffer, binary.LittleEndian, mesh.indices); err != nil {
		test.Fatal(err)
	}
	for parts.buffer.Len()%4 != 0 {
		parts.buffer.WriteByte(0)
	}
	parts.accessors = append(parts.accessors,
		map[string]any{"bufferView": len(parts.bufferViews) - 2, "componentType": 5126, "count": len(mesh.positions) / 3, "type": "VEC3", "min": minimum, "max": maximum},
		map[string]any{"bufferView": len(parts.bufferViews) - 1, "componentType": 5123, "count": len(mesh.indices), "type": "SCALAR"})
	parts.meshes = append(parts.meshes, map[string]any{"primitives": []any{map[string]any{
		"attributes": map[string]any{"POSITION": len(parts.accessors) - 2}, "indices": len(parts.accessors) - 1, "material": material}}})
}

// positionBounds are the smallest and largest x, y and z of xyz triples, which glTF asks of a
// position accessor.
func positionBounds(positions []float32) (minimum, maximum [3]float32) {
	minimum, maximum = [3]float32{math.MaxFloat32, math.MaxFloat32, math.MaxFloat32}, [3]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
	for index, value := range positions {
		minimum[index%3], maximum[index%3] = min(minimum[index%3], value), max(maximum[index%3], value)
	}
	return minimum, maximum
}

// islandDocument is the island's glTF document over its parts: the nodes with their label and
// ground, the materials, and the sea and wind in the scene's extras.
func islandDocument(parts *islandParts) map[string]any {
	return map[string]any{
		"asset": map[string]any{"version": "2.0", "generator": "go-renderer's gltf tests (gltf_test.go)"},
		"scene": 0,
		"scenes": []any{map[string]any{"nodes": []int{0, 1}, "extras": map[string]any{"environment": map[string]any{
			"water": map[string]any{"level": 1, "size": 2000, "shallow": []float32{0.1, 0.5, 0.55, 1}, "deep": []float32{0.02, 0.12, 0.25, 1}},
			"wind":  map[string]any{"direction": []float32{1, 0, 0.3}, "strength": 0.5},
		}}}},
		"nodes": []any{
			map[string]any{"name": "island", "mesh": 0, "extras": map[string]any{"ground": true}},
			map[string]any{"name": "lighthouse", "mesh": 1, "translation": []float32{0, 4, 0}, "children": []int{2},
				"extras": map[string]any{"label": "North Point", "icon": "lightbulb", "badge": "lit"}},
			map[string]any{"name": "lamp", "mesh": 2, "translation": []float32{0, 8, 0}},
		},
		"meshes": parts.meshes,
		"materials": []any{
			map[string]any{"name": "grass", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float32{0.45, 0.6, 0.3, 1}},
				"extras": map[string]any{"texture": "grass", "textureScale": 0.25}},
			map[string]any{"name": "whitewash", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float32{0.9, 0.9, 0.85, 1}}},
			map[string]any{"name": "lamp", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float32{1, 0.85, 0.3, 1}},
				"extras": map[string]any{"kind": "glow"}},
		},
		"accessors":   parts.accessors,
		"bufferViews": parts.bufferViews,
		"buffers":     []any{map[string]any{"byteLength": parts.buffer.Len()}},
	}
}

// Lesson 6 opens docs/3-the-quest/island.glb, so the file there is the one this test writes:
// `go test ./gltf -run TutorialsIsland -update-island` writes it again after a change here.
func TestTheTutorialsIslandIsTheOneItsMakerWrites(test *testing.T) {
	made := islandFile(test)
	if *updateTutorialIsland {
		if err := os.WriteFile(tutorialIslandPath, made, 0o644); err != nil {
			test.Fatal(err)
		}
	}
	kept, err := os.ReadFile(tutorialIslandPath)
	if err != nil {
		test.Fatal(err)
	}
	if !bytes.Equal(kept, made) {
		test.Error("docs/3-the-quest/island.glb is not the island this test makes: run it with -update-island")
	}
}

// Lesson 6's checkpoint promises that the island's label and walkable ground come with the file,
// and its code finds the lamp by name. Its sea comes with the water package's reader
// (waterfile's TestTheIslandFileOpensWithItsSea).
func TestTheTutorialsIslandBringsItsLabelGroundAndLamp(test *testing.T) {
	world, err := LoadScene(tutorialIslandPath)
	if err != nil {
		test.Fatal(err)
	}
	if height, onGround := world.GroundHeight(0, 0); !onGround || math.Abs(float64(height)-islandHillHeight) > 0.01 {
		test.Errorf("the ground in the middle is %v (found %v), want %v", height, onGround, islandHillHeight)
	}
	if labels := world.Overlay.Labels; len(labels) != 1 || labels[0].Text != "North Point" {
		test.Errorf("the labels are %+v, want North Point", labels)
	}
	lamp := findIslandNode(world.Nodes, "lamp")
	if lamp == nil || lamp.Mesh == nil || lamp.Mesh.Material.Kind != scene.GlowKind {
		test.Errorf("the lamp is %+v, want a glowing mesh", lamp)
	}
}

// findIslandNode is lesson 6's findNode.
func findIslandNode(nodes []*scene.Node, name string) *scene.Node {
	for _, node := range nodes {
		if node.Name == name {
			return node
		}
		if found := findIslandNode(node.Children, name); found != nil {
			return found
		}
	}
	return nil
}

// scenesFromFilesLesson is the lesson that tells a newcomer what the loader reads of a file.
const scenesFromFilesLesson = "../docs/3-the-quest/6-scenes-from-files.md"

// The loader reads what the lesson lists and passes over the rest of a glTF 2.0 file without a
// word: a node's camera, the file's animations, a node's skin (its mesh is drawn as it stands),
// a primitive's morph targets, the lights of KHR_lights_punctual, and the material extensions
// (KHR_materials_unlit, _emissive_strength…) a file uses without requiring them. Someone whose
// file comes out still, unskinned or unlit learns why only from the lesson, so it names each.
func TestTheLessonOnFilesNamesWhatTheLoaderPassesOver(test *testing.T) {
	lesson, err := os.ReadFile(scenesFromFilesLesson)
	if err != nil {
		test.Fatal(err)
	}
	for _, passedOver := range []string{"cameras", "animations", "skins", "morph targets", "KHR_lights_punctual", "KHR_materials_"} {
		if !strings.Contains(string(lesson), passedOver) {
			test.Errorf("%s never says the loader does not read %s", scenesFromFilesLesson, passedOver)
		}
	}
}

// What the loader does not read is passed over, never refused: a file with a camera, an
// animation, a skin, morph targets and extensions it uses without requiring (lights, an unlit
// material) still opens, with its triangle.
func TestAFileWithPartsTheLoaderDoesNotReadStillOpens(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	document := triangleDocument(positions)
	node := document["nodes"].([]any)[0].(map[string]any)
	node["camera"], node["skin"] = 0, 0
	node["extensions"] = map[string]any{"KHR_lights_punctual": map[string]any{"light": 0}}
	document["cameras"] = []any{map[string]any{"type": "perspective", "perspective": map[string]any{"yfov": 1, "znear": 0.1}}}
	document["skins"] = []any{map[string]any{"joints": []int{0}}}
	document["animations"] = []any{map[string]any{"channels": []any{}, "samplers": []any{}}}
	document["extensionsUsed"] = []string{"KHR_lights_punctual", "KHR_materials_unlit"}
	document["extensions"] = map[string]any{"KHR_lights_punctual": map[string]any{"lights": []any{map[string]any{"type": "point"}}}}
	document["materials"] = []any{map[string]any{"extensions": map[string]any{"KHR_materials_unlit": map[string]any{}}}}
	primitive := document["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)
	primitive["material"], primitive["targets"] = 0, []any{map[string]any{"POSITION": 0}}
	content, err := os.ReadFile(writeGLB(test, document, positions))
	if err != nil {
		test.Fatal(err)
	}
	world, err := ReadScene(bytes.NewReader(content))
	if err != nil {
		test.Fatalf("a file with parts the loader passes over: %v", err)
	}
	if len(world.Nodes) != 1 || world.Nodes[0].Mesh == nil {
		test.Fatalf("its triangle is not there: %d nodes", len(world.Nodes))
	}
	if kind := world.Nodes[0].Mesh.Material.Kind; kind != scene.UnlitKind {
		test.Errorf("its KHR_materials_unlit material is of kind %v, want unlit", kind)
	}
}

// The loader reads KHR_materials_unlit, so a file may require it and still open.
func TestAFileThatRequiresUnlitMaterialsOpens(test *testing.T) {
	positions := littleEndianFloats(0, 0, 0, 10, 0, 0, 0, 10, 10)
	document := triangleDocument(positions)
	document["extensionsUsed"] = []string{"KHR_materials_unlit"}
	document["extensionsRequired"] = []string{"KHR_materials_unlit"}
	content, err := os.ReadFile(writeGLB(test, document, positions))
	if err != nil {
		test.Fatal(err)
	}
	if _, err := ReadScene(bytes.NewReader(content)); err != nil {
		test.Errorf("a file that requires KHR_materials_unlit: %v", err)
	}
}
