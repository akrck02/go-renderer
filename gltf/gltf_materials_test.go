package gltf

import (
	"encoding/json"
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

// A masked material is cut under its alphaCutoff, or under 0.5 when it gives none, as glTF says,
// and is not blended: a leaf of opacity 0.2 is not drawn at all. An opaque or blended one is cut
// nowhere, whatever alphaCutoff it carries; only a blended one is transparent.
func TestOnlyAMaskedMaterialIsCutUnderItsOpacity(test *testing.T) {
	for _, material := range []struct {
		mode            string
		cutoff          any
		wantCut         float32
		wantTransparent bool
	}{
		{"MASK", 0.3, 0.3, false},
		{"MASK", nil, 0.5, false},
		{"OPAQUE", 0.3, 0, false},
		{"BLEND", 0.3, 0, true},
	} {
		document, data := maskedTriangle()
		definition := document["materials"].([]any)[0].(map[string]any)
		definition["alphaMode"] = material.mode
		delete(definition, "alphaCutoff")
		if material.cutoff != nil {
			definition["alphaCutoff"] = material.cutoff
		}
		loaded, err := LoadScene(writeGLB(test, document, data))
		if err != nil {
			test.Fatal(err)
		}
		read := loaded.Nodes[0].Mesh.Material
		if read.AlphaCutoff != material.wantCut || read.Transparent != material.wantTransparent {
			test.Errorf("alphaMode %s with alphaCutoff %v is cut under %v, transparent %v; want %v, %v",
				material.mode, material.cutoff, read.AlphaCutoff, read.Transparent, material.wantCut, material.wantTransparent)
		}
	}
}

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

// KHR_materials_unlit is how exporters write a material that ignores the light (Blender's
// "Background" shader, a baked look): it reads as unlit, unless the extras name another kind.
func TestAMaterialOfKHRMaterialsUnlitIsUnlit(test *testing.T) {
	var definitions []gltfMaterialDefinition
	err := json.Unmarshal([]byte(`[
		{"name": "sign", "extensions": {"KHR_materials_unlit": {}}},
		{"name": "lamp", "extensions": {"KHR_materials_unlit": {}}, "extras": {"kind": "glow"}},
		{"name": "plain"},
		{"name": "board", "extensions": {"KHR_materials_unlit": {}}, "extras": {"kind": "lit"}}
	]`), &definitions)
	if err != nil {
		test.Fatal(err)
	}
	file := &gltfFile{content: gltfContent{document: gltfDocument{Materials: definitions}}}
	materials, err := file.buildMaterials()
	if err != nil {
		test.Fatal(err)
	}
	for index, want := range []scene.MaterialKind{scene.UnlitKind, scene.GlowKind, scene.LitKind, scene.LitKind} {
		if materials[index].Kind != want {
			test.Errorf("material %d is of kind %v, want %v", index, materials[index].Kind, want)
		}
	}
}

func TestMaterialExtrasGiveBuiltInTexturesAndGlow(test *testing.T) {
	file := &gltfFile{content: gltfContent{document: gltfDocument{Materials: []gltfMaterialDefinition{
		{Name: "street", Extras: map[string]any{"kind": "lit", "texture": "cobbles", "textureScale": 0.5}},
		{Name: "flowers", Extras: map[string]any{"kind": "glow"}},
		{Name: "odd", Extras: map[string]any{"texture": "marble"}},
	}}}}
	materials, err := file.buildMaterials()
	if err != nil {
		test.Fatal(err)
	}
	cobbles, _ := scene.BuiltInTexture("cobbles")
	if materials[0].Texture == nil || materials[0].Texture.Picture != cobbles.Picture || materials[0].TextureScale != [2]float32{0.5, 0.5} {
		test.Errorf("street: %+v", materials[0])
	}
	if materials[1].Kind != scene.GlowKind {
		test.Errorf("flowers should glow: %+v", materials[1])
	}
	if materials[2].Texture != nil {
		test.Errorf("an unknown texture is none: %+v", materials[2])
	}
}

func TestTheOldPatternExtrasStillGiveTheirTextureWithCellsOfTheirSize(test *testing.T) {
	file := &gltfFile{content: gltfContent{document: gltfDocument{Materials: []gltfMaterialDefinition{
		{Name: "street", Extras: map[string]any{"pattern": "cobbles", "patternScale": 0.5}},
	}}}}
	materials, err := file.buildMaterials()
	if err != nil {
		test.Fatal(err)
	}
	cobbles, _ := scene.BuiltInTexture("cobbles")
	// five cobbles a repeat, each half a unit: a repeat every 2.5 units
	if materials[0].Texture == nil || materials[0].Texture.Picture != cobbles.Picture || materials[0].TextureScale != [2]float32{0.4, 0.4} {
		test.Errorf("street: texture %+v (cobbles' picture %p), scale %v", materials[0].Texture, cobbles.Picture, materials[0].TextureScale)
	}
}

// A primitive's material number must name a material, as a texture's sampler number must name a
// sampler: one that names none is refused, not drawn in the default material as if none were set.
func TestAPrimitiveWhoseMaterialDoesNotExistIsInvalid(test *testing.T) {
	expectInvalidGLTF(test, func(document map[string]any) {
		document["materials"] = []any{map[string]any{"name": "stone"}}
		primitive := document["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)
		primitive["material"] = 5
	})
}
