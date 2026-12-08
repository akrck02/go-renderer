package loaders

import (
	"math"
	"slices"
	"strconv"

	"github.com/akrck02/go-renderer/scene"
)

// The parts of a glTF document that lay a picture over a material: the material names a texture,
// the texture a picture (an image) and how to read it (a sampler).

type gltfTextureUsage struct {
	Index      int `json:"index"`
	UVSet      int `json:"texCoord"` // which UV set, TEXCOORD_<n>, lays the texture
	Extensions struct {
		Transform *gltfTextureTransform `json:"KHR_texture_transform"`
	} `json:"extensions"`
}

// gltfTextureTransform is KHR_texture_transform: the texture is read at the UVs scaled, then
// turned by rotation (radians), then moved by offset. gltfpack writes one to undo UVs it
// quantized over the range they span.
type gltfTextureTransform struct {
	Offset   [2]float32  `json:"offset"`
	Rotation float32     `json:"rotation"`
	Scale    *[2]float32 `json:"scale"`    // none is [1, 1]
	UVSet    *int        `json:"texCoord"` // a UV set to use instead of the texture's own
}

// primitiveUVs are the UVs a primitive's base colour texture is laid with: the UV set it names
// (TEXCOORD_0 unless it or its transform says otherwise), moved by its transform. A transformed
// set is a copy of its own, since a UV accessor may be shared by meshes whose materials move it
// differently, or not at all.
func (file *gltfFile) primitiveUVs(primitive gltfPrimitiveDefinition) ([]float32, error) {
	usage, textured := file.baseColorUsage(primitive)
	transform := usage.Extensions.Transform
	set := "TEXCOORD_" + strconv.Itoa(usage.uvSet())
	accessor, found := primitive.Attributes[set]
	if !found && textured { // a texture with nothing to lie on: glTF says the set must be there
		return nil, wrap(InvalidGLTF, "a texture laid by "+set+", which its primitive does not have", nil)
	}
	if !found {
		return nil, nil
	}
	if transform == nil {
		uvs, _, err := file.content.ownedAccessor(accessor)
		return uvs, err
	}
	uvs, _, err := file.content.readAccessor(accessor)
	if err != nil {
		return nil, err
	}
	if err := file.content.memory.reserve(int64(len(uvs)), bytesPerFloat, "transformed UVs of accessor "+strconv.Itoa(accessor)); err != nil {
		return nil, err
	}
	moved := slices.Clone(uvs)
	transform.apply(moved)
	return moved, nil
}

// uvSet is the UV set a texture is laid with: its transform's texCoord, which KHR_texture_transform
// lets override the texture's own, or else the texture's.
func (usage gltfTextureUsage) uvSet() int {
	if transform := usage.Extensions.Transform; transform != nil && transform.UVSet != nil {
		return *transform.UVSet
	}
	return usage.UVSet
}

// baseColorUsage is how a primitive's material lays its base colour texture, and whether it has
// one; with no material or texture, the first UV set as it is. A material number that names none
// is refused where the primitive is built (primitiveMaterial).
func (file *gltfFile) baseColorUsage(primitive gltfPrimitiveDefinition) (gltfTextureUsage, bool) {
	if primitive.Material == nil || *primitive.Material < 0 || *primitive.Material >= len(file.content.document.Materials) {
		return gltfTextureUsage{}, false
	}
	if usage := file.content.document.Materials[*primitive.Material].PbrMetallicRoughness.BaseColorTexture; usage != nil {
		return *usage, true
	}
	return gltfTextureUsage{}, false
}

// apply moves UVs (u, v pairs) where a texture transform reads them, in place, as the
// extension's matrix offset × rotation × scale does. Done at load, it costs nothing per frame,
// and the material keeps no rotation, which scene.Material cannot hold.
func (transform *gltfTextureTransform) apply(uvs []float32) {
	scale := [2]float32{1, 1}
	if transform.Scale != nil {
		scale = *transform.Scale
	}
	sine, cosine := math.Sincos(float64(transform.Rotation))
	for index := 0; index+1 < len(uvs); index += 2 {
		textureU, textureV := uvs[index]*scale[0], uvs[index+1]*scale[1]
		uvs[index] = float32(cosine)*textureU + float32(sine)*textureV + transform.Offset[0]
		uvs[index+1] = -float32(sine)*textureU + float32(cosine)*textureV + transform.Offset[1]
	}
}

type gltfTextureDefinition struct {
	Sampler *int `json:"sampler"`
	Source  *int `json:"source"`
}

type gltfSamplerDefinition struct {
	MagFilter int `json:"magFilter"`
	WrapS     int `json:"wrapS"`
}

// The specification's numbers for a sampler's settings.
const (
	nearestFilter  = 9728
	clampToEdge    = 33071
	mirroredRepeat = 33648
)

// applyBaseColorTexture gives a material the texture its base colour names, if any.
func (file *gltfFile) applyBaseColorTexture(material *scene.Material, usage *gltfTextureUsage) error {
	if usage == nil {
		return nil
	}
	texture, err := file.textures.texture(&file.content, usage.Index)
	material.Texture = texture
	return err
}

// texture makes the document's texture of a number, once: every material that names it shares it.
func (textures *gltfTextures) texture(content *gltfContent, number int) (*scene.Texture, error) {
	if texture, made := textures.made[number]; made {
		return texture, nil
	}
	if err := checkNumber("texture", number, len(content.document.Textures)); err != nil {
		return nil, err
	}
	definition := content.document.Textures[number]
	if definition.Source == nil || *definition.Source < 0 || *definition.Source >= len(content.document.Images) {
		return nil, wrap(InvalidGLTF, "texture "+strconv.Itoa(number)+" has no picture", nil)
	}
	picture, err := textures.picture(content, *definition.Source)
	if err != nil {
		return nil, err
	}
	texture := &scene.Texture{Picture: picture}
	if err := applySampler(content, texture, definition.Sampler); err != nil {
		return nil, err
	}
	if textures.made == nil {
		textures.made = map[int]*scene.Texture{}
	}
	textures.made[number] = texture
	return texture, nil
}

// applySampler reads how a texture wraps (along u: scene.Texture has one wrap) and whether it is
// sharp (magnified to the nearest pixel). Without a sampler a texture repeats, smooth.
// A sampler number that names none is invalid, as a texture's or a picture's is.
func applySampler(content *gltfContent, texture *scene.Texture, number *int) error {
	if number == nil {
		return nil
	}
	if err := checkNumber("sampler", *number, len(content.document.Samplers)); err != nil {
		return err
	}
	sampler := content.document.Samplers[*number]
	texture.Sharp = sampler.MagFilter == nearestFilter
	switch sampler.WrapS {
	case clampToEdge:
		texture.Wrap = scene.Clamp
	case mirroredRepeat:
		texture.Wrap = scene.Mirror
	}
	return nil
}
