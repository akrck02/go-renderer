package loaders

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"runtime"
	"slices"
	"strings"
	"testing"
)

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
		"materials": []any{map[string]any{"extras": map[string]any{"kind": "water", "texture": "cobbles", "textureScale": 2, "sway": 0.5}}},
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
// and water whose level varies over two cells.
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
	water := map[string]any{"level": 1, "deep": []float32{0, 0, 0.5, 1}, "variation": map[string]any{
		"minimum": []float32{0, 0}, "maximum": []float32{10, 10}, "columns": 2, "rows": 1, "inPhase": 1, "inQuadrature": 1}}
	document["scenes"].([]any)[0].(map[string]any)["extras"] = map[string]any{"environment": map[string]any{
		"sunDirection": []float32{0, 1, 1}, "ambient": 0.3, "fog": map[string]any{"near": 10, "far": 100},
		"snow": map[string]any{"level": 5}, "wind": map[string]any{"strength": 2}, "water": water, "sky": sky,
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
