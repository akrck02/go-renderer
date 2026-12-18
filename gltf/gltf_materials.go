package gltf

import (
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// alphaCutoffOf is the opacity a material is cut under: its alphaCutoff for alphaMode MASK, or 0,
// which cuts nothing, for the others (glTF ignores alphaCutoff there).
func alphaCutoffOf(definition gltfMaterialDefinition) float32 {
	if definition.AlphaMode != "MASK" {
		return 0
	}
	if definition.AlphaCutoff == nil {
		return defaultAlphaCutoff
	}
	return *definition.AlphaCutoff
}

func (file *gltfFile) buildMaterials() ([]*scene.Material, error) {
	materials := make([]*scene.Material, len(file.content.document.Materials))
	for materialNumber, definition := range file.content.document.Materials {
		materials[materialNumber] = &scene.Material{
			Name:        definition.Name,
			Kind:        materialKindOf(definition),
			BaseColor:   vectorOrDefault(definition.PbrMetallicRoughness.BaseColorFactor, graphics.Vector{1, 1, 1, 1}),
			DoubleSided: definition.DoubleSided,
			Transparent: definition.AlphaMode == "BLEND",
			AlphaCutoff: alphaCutoffOf(definition),
			Sway:        ExtraNumber(definition.Extras, "sway", 0),
			DepthBias:   ExtraNumber(definition.Extras, "depthBias", 0),
		}
		materials[materialNumber].Foliage = definition.Extras["foliage"] == true
		if err := file.applyBaseColorTexture(materials[materialNumber], definition.PbrMetallicRoughness.BaseColorTexture); err != nil {
			return nil, err
		}
		if materials[materialNumber].Texture == nil {
			applyBuiltInTexture(materials[materialNumber], definition.Extras)
		}
		if err := file.readMaterialExtensions(materials[materialNumber], definition.Extras); err != nil {
			return nil, err
		}
	}
	return materials, nil
}

// applyBuiltInTexture gives a material the built-in texture its extras name ("texture": "cobbles"),
// repeated "textureScale" times a unit of UV (1 when unset). An unknown name gives none. The older
// "pattern" and "patternScale" still work (deprecated): see applyPatternExtras.
func applyBuiltInTexture(material *scene.Material, extras map[string]any) {
	name, named := extras["texture"].(string)
	if !named {
		applyPatternExtras(material, extras)
		return
	}
	material.Texture, _ = scene.BuiltInTexture(name) // an unknown name leaves the material plain
	scale := ExtraNumber(extras, "textureScale", 0)
	material.TextureScale = [2]float32{scale, scale}
}

// cellsPerRepeat is how many of a pattern's cells (a stone, a course, a shingle row, a board) one
// repeat of its built-in texture holds.
var cellsPerRepeat = map[string]float32{"cobbles": 5, "masonry": 4, "plaster": 4, "shingles": 6, "planks": 4, "grass": 4}

// applyPatternExtras reads the deprecated "pattern" (a built-in texture's name) and "patternScale"
// (the size of one cell in units of the model, as the procedural patterns had it), turned into
// a texture and the repeats per unit of UV that give cells of that size.
func applyPatternExtras(material *scene.Material, extras map[string]any) {
	name, named := extras["pattern"].(string)
	if !named {
		return
	}
	material.Texture, _ = scene.BuiltInTexture(name) // an unknown name leaves the material plain
	cellSize := ExtraNumber(extras, "patternScale", 0)
	if material.Texture == nil || cellSize <= 0 {
		return
	}
	scale := 1 / (cellSize * cellsPerRepeat[name])
	material.TextureScale = [2]float32{scale, scale}
}

// materialKindOf is a material's kind: the one its extras name (extras.kind), or else unlit for a
// material of KHR_materials_unlit, as exporters write a material that ignores the light, or lit.
func materialKindOf(definition gltfMaterialDefinition) scene.MaterialKind {
	switch definition.Extras["kind"] {
	case "lit":
		return scene.LitKind
	case "unlit":
		return scene.UnlitKind
	case "glow":
		return scene.GlowKind
	}
	if definition.Extensions.Unlit != nil {
		return scene.UnlitKind
	}
	return scene.LitKind
}

type gltfMaterialDefinition struct {
	Name                 string `json:"name"`
	PbrMetallicRoughness struct {
		BaseColorFactor  []float32         `json:"baseColorFactor"`
		BaseColorTexture *gltfTextureUsage `json:"baseColorTexture"`
	} `json:"pbrMetallicRoughness"`
	DoubleSided bool           `json:"doubleSided"`
	AlphaMode   string         `json:"alphaMode"`
	AlphaCutoff *float32       `json:"alphaCutoff"`
	Extras      map[string]any `json:"extras"`
	Extensions  struct {
		Unlit *struct{} `json:"KHR_materials_unlit"` // present, even empty, for an unlit material
	} `json:"extensions"`
}

// defaultAlphaCutoff is the opacity a material of alphaMode MASK is cut under when it gives none,
// as glTF says.
const defaultAlphaCutoff = 0.5
