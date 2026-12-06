package loaders

import (
	"testing"

	"github.com/akrck02/go-renderer/failure"
)

// Hunter q, round 67: what the glTF specification asks of a loader, against what LoadScene does.

// maskedTriangle is a document of one red triangle, its material cut by alphaMode MASK at 0.5
// with an opacity of 0.2, and its buffer.
func maskedTriangle() (map[string]any, []byte) {
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	return map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":  []any{map[string]any{"name": "card", "mesh": 0}},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0}, "material": 0}}}},
		"materials": []any{map[string]any{"alphaMode": "MASK", "alphaCutoff": 0.5,
			"pbrMetallicRoughness": map[string]any{"baseColorFactor": []float32{1, 0, 0, 0.2}}}},
		"accessors":   []any{map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteLength": len(positions)}},
		"buffers":     []any{map[string]any{"byteLength": len(positions)}},
	}, positions
}

// A file that requires an extension the loader does not know (Draco compression, which leaves its
// accessors with no data of their own) is refused, with a code: glTF says "if a required extension
// is not supported, the loader must not load the asset". extensionsRequired is not read at all,
// so such a file loads, its compressed meshes read as accessors of zeros.
func TestAFileRequiringAnUnknownExtensionIsRefusedWithACode(test *testing.T) {
	test.Skip("hunter: extensionsRequired is not read: a file requiring KHR_draco_mesh_compression loads with no error (severity 2, pre-existing)")
	document, data := maskedTriangle()
	document["extensionsUsed"] = []string{"KHR_draco_mesh_compression"}
	document["extensionsRequired"] = []string{"KHR_draco_mesh_compression"}
	_, err := LoadScene(writeGLB(test, document, data))
	if err == nil || failure.CodeOf(err) == nil {
		test.Errorf("a file requiring Draco loaded, err %v", err)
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

// A material cut by alphaMode MASK shows nothing where its opacity is under alphaCutoff: a red
// triangle at 0.2 under a cutoff of 0.5 is not drawn (leaves and fences are cut so). MASK is read
// as OPAQUE, the cutoff is dropped, and the triangle is drawn whole, opaque red.
func TestAMaskedMaterialUnderItsCutoffIsNotDrawn(test *testing.T) {
	document, data := maskedTriangle()
	loaded, err := LoadScene(writeGLB(test, document, data))
	if err != nil {
		test.Fatal(err)
	}
	// (producer a: an opaque material now shows only where its opacity reaches its AlphaCutoff;
	// gles and opengl test that it is cut on screen)
	material := loaded.Nodes[0].Mesh.Material
	if !material.Transparent && material.BaseColor[3] >= material.AlphaCutoff {
		test.Errorf("the masked triangle is drawn opaque: %+v", *material)
	}
	if material.Transparent || material.AlphaCutoff != 0.5 {
		test.Errorf("the masked material is read as transparent %v, cut under %v; want opaque, cut under 0.5", material.Transparent, material.AlphaCutoff)
	}
}

// A water variation with a negative number of columns and of rows, whose product matches its
// values, is refused as invalid: read as it is, the grid's next column is -3, and the first
// OffsetAt reads before the grid's start and panics.
func TestAWaterVariationWithNegativeSidesIsRefused(test *testing.T) {
	test.Skip("hunter: columns -2 and rows -3 pass the values check (6 = -2 × -3), and OffsetAt then indexes the grid at a negative place and panics (severity 3, pre-existing)")
	document, _ := maskedTriangle()
	positions := littleEndianFloats(0, 0, 0, 1, 0, 0, 0, 0, 1)
	heights := littleEndianFloats(1, 2, 3, 4, 5, 6)
	data := append(append([]byte{}, positions...), heights...)
	document["accessors"] = []any{
		map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"},
		map[string]any{"bufferView": 1, "componentType": 5126, "count": 6, "type": "SCALAR"},
	}
	document["bufferViews"] = []any{
		map[string]any{"buffer": 0, "byteLength": len(positions)},
		map[string]any{"buffer": 0, "byteOffset": len(positions), "byteLength": len(heights)},
	}
	document["buffers"] = []any{map[string]any{"byteLength": len(data)}}
	variation := map[string]any{"minimum": []float32{0, 0}, "maximum": []float32{10, 10}, "columns": -2, "rows": -3, "inPhase": 1, "inQuadrature": 1}
	document["scenes"] = []any{map[string]any{"nodes": []int{0}, "extras": map[string]any{"environment": map[string]any{"water": map[string]any{"level": 0, "variation": variation}}}}}
	loaded, err := LoadScene(writeGLB(test, document, data))
	if err != nil {
		return // refused: what the file says cannot be drawn
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			test.Errorf("the loaded water's OffsetAt panicked: %v", recovered)
		}
	}()
	loaded.Environment.Water.Variation.OffsetAt(5, 5)
}
