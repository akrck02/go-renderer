package loaders

import (
	"bytes"
	"encoding/json"
	"runtime"
	"testing"
)

// mostBytesPerFuzzedFile is how much a fuzzed file may make the loader allocate: the memory
// allowance's floor (256 MiB) for a small file, and room for the decoding around it. More is a
// file that slipped past the allowance.
const mostBytesPerFuzzedFile = 320 << 20

// fuzzSeeds are documents of the tests, each as JSON and its binary chunk: a masked triangle, one
// quantized and required, one textured with an embedded picture, and one instanced.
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
	masked, data := maskedTriangle()
	add(masked, data)
	required, data := maskedTriangle()
	required["extensionsRequired"] = []string{"KHR_mesh_quantization", "KHR_texture_transform"}
	add(required, data)
	positions, uvs := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1), littleEndianFloats(0, 0, 1, 0, 0, 1)
	textured := texturedTriangle(uvs, positions, map[string]any{"uri": "data:image/png;base64,AAAA"})
	add(textured, append(append([]byte{}, positions...), uvs...))
	instanced, data := maskedTriangle()
	instanced["nodes"] = []any{map[string]any{"mesh": 0, "extensions": map[string]any{"EXT_mesh_gpu_instancing": map[string]any{
		"attributes": map[string]int{"TRANSLATION": 0}}}}}
	add(instanced, data)
	return seeds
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
		file := &gltfFile{memory: memoryAllowance{fileBytes: int64(len(content))}}
		if file.parseGLBContainer(content) == nil && file.loadBuffers() == nil {
			file.buildModel() // as LoadModel does, from the same content; an error is a refusal
		}
		runtime.ReadMemStats(&after)
		if allocated := after.TotalAlloc - before.TotalAlloc; allocated > mostBytesPerFuzzedFile {
			test.Errorf("a file of %d bytes made the loader allocate %d MiB", len(content), allocated>>20)
		}
	})
}
