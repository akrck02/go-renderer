package loaders

import (
	"bytes"
	"math"
	"slices"
	"strconv"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/scene"
)

// The parts of a glTF document that lay a picture over a material: the material names a texture,
// the texture a picture (an image) and how to read it (a sampler).

type gltfTextureUsage struct {
	Index      int `json:"index"`
	TexCoord   int `json:"texCoord"` // which UV set, TEXCOORD_<n>, lays the texture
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
	TexCoord *int        `json:"texCoord"` // a UV set to use instead of the texture's own
}

// primitiveUVs are the UVs a primitive's base colour texture is laid with: the UV set it names
// (TEXCOORD_0 unless it or its transform says otherwise), moved by its transform. A transformed
// set is a copy of its own, since a UV accessor may be shared by meshes whose materials move it
// differently, or not at all.
func (file *gltfFile) primitiveUVs(primitive gltfPrimitiveDefinition) ([]float32, error) {
	usage := file.baseColorUsage(primitive)
	transform := usage.Extensions.Transform
	accessor, found := primitive.Attributes["TEXCOORD_"+strconv.Itoa(usage.uvSet())]
	if !found {
		return nil, nil
	}
	if transform == nil {
		uvs, _, err := file.ownedAccessor(accessor)
		return uvs, err
	}
	uvs, _, err := file.readAccessor(accessor)
	if err != nil {
		return nil, err
	}
	if err := file.memory.reserve(int64(len(uvs)), bytesPerFloat, "transformed UVs of accessor "+strconv.Itoa(accessor)); err != nil {
		return nil, err
	}
	moved := slices.Clone(uvs)
	transform.apply(moved)
	return moved, nil
}

// uvSet is the UV set a texture is laid with: its transform's texCoord, which KHR_texture_transform
// lets override the texture's own, or else the texture's.
func (usage gltfTextureUsage) uvSet() int {
	if transform := usage.Extensions.Transform; transform != nil && transform.TexCoord != nil {
		return *transform.TexCoord
	}
	return usage.TexCoord
}

// baseColorUsage is how a primitive's material lays its base colour texture; with no material or
// texture, the first UV set as it is.
func (file *gltfFile) baseColorUsage(primitive gltfPrimitiveDefinition) gltfTextureUsage {
	if primitive.Material == nil || *primitive.Material < 0 || *primitive.Material >= len(file.document.Materials) {
		return gltfTextureUsage{}
	}
	if usage := file.document.Materials[*primitive.Material].PbrMetallicRoughness.BaseColorTexture; usage != nil {
		return *usage
	}
	return gltfTextureUsage{}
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
		u, v := uvs[index]*scale[0], uvs[index+1]*scale[1]
		uvs[index] = float32(cosine)*u + float32(sine)*v + transform.Offset[0]
		uvs[index+1] = -float32(sine)*u + float32(cosine)*v + transform.Offset[1]
	}
}

type gltfTextureDefinition struct {
	Sampler *int `json:"sampler"`
	Source  *int `json:"source"`
}

type gltfImageDefinition struct {
	URI        string `json:"uri"`
	BufferView *int   `json:"bufferView"`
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
	texture, err := file.texture(usage.Index)
	material.Texture = texture
	return err
}

// texture makes the document's texture of a number, once: every material that names it shares it.
func (file *gltfFile) texture(number int) (*scene.Texture, error) {
	if texture, made := file.textures[number]; made {
		return texture, nil
	}
	if number < 0 || number >= len(file.document.Textures) {
		return nil, failure.Wrap(InvalidGLTF, "texture "+strconv.Itoa(number)+" does not exist", nil)
	}
	definition := file.document.Textures[number]
	if definition.Source == nil || *definition.Source < 0 || *definition.Source >= len(file.document.Images) {
		return nil, failure.Wrap(InvalidGLTF, "texture "+strconv.Itoa(number)+" has no picture", nil)
	}
	picture, err := file.picture(*definition.Source)
	if err != nil {
		return nil, err
	}
	texture := &scene.Texture{Picture: picture}
	file.applySampler(texture, definition.Sampler)
	if file.textures == nil {
		file.textures = map[int]*scene.Texture{}
	}
	file.textures[number] = texture
	return texture, nil
}

// applySampler reads how a texture wraps (along u: scene.Texture has one wrap) and whether it is
// sharp (magnified to the nearest pixel). Without a sampler a texture repeats, smooth.
func (file *gltfFile) applySampler(texture *scene.Texture, number *int) {
	if number == nil || *number < 0 || *number >= len(file.document.Samplers) {
		return
	}
	sampler := file.document.Samplers[*number]
	texture.Sharp = sampler.MagFilter == nearestFilter
	switch sampler.WrapS {
	case clampToEdge:
		texture.Wrap = scene.Clamp
	case mirroredRepeat:
		texture.Wrap = scene.Mirror
	}
}

// picture reads the document's image of a number, once: from a buffer view of the file, a data
// URI, or a file beside the scene's. Textures that name one image with other samplers share its
// picture, so the scene holds its pixels once, under one ID; a renderer without sampler objects
// may still upload it once for each sampling.
func (file *gltfFile) picture(number int) (*draw2d.Image, error) {
	if picture, decoded := file.pictures[number]; decoded {
		return picture, nil
	}
	content, name, err := file.imageContent(file.document.Images[number])
	if err != nil {
		return nil, err
	}
	if err := file.reservePixels(content, "texture picture "+name); err != nil {
		return nil, err
	}
	picture, err := draw2d.DecodeImage(bytes.NewReader(content))
	if err != nil {
		return nil, failure.Wrap(ImageNotDecoded, "texture picture "+name, err)
	}
	if file.pictures == nil {
		file.pictures = map[int]*draw2d.Image{}
	}
	file.pictures[number] = picture
	return picture, nil
}

// reservePixels counts what decoding a picture takes against the file's allowance, from what its
// header declares, before it is decoded: a picture of a few kilobytes may declare 12,000 × 12,000
// pixels, hundreds of megabytes once decoded, and a 16-bit PNG takes three times what 4 bytes a
// pixel would count (draw2d.DecodingBytes).
func (file *gltfFile) reservePixels(content []byte, name string) error {
	decodingBytes, err := draw2d.DecodingBytes(content)
	if err != nil {
		return failure.Wrap(ImageNotDecoded, name, err)
	}
	return file.memory.reserve(decodingBytes, bytesPerByte, "the pixels of "+name)
}

// imageContent is an image's encoded bytes, and a name for it in errors.
func (file *gltfFile) imageContent(definition gltfImageDefinition) ([]byte, string, error) {
	if definition.BufferView != nil {
		content, err := file.bufferViewBytes(*definition.BufferView)
		return content, "in buffer view " + strconv.Itoa(*definition.BufferView), err
	}
	content, err := file.uriContent(definition.URI, "a texture's picture")
	if isDataURI(definition.URI) {
		return content, "in a data URI", err
	}
	return content, definition.URI, err
}

// bufferViewBytes are the bytes of a buffer view.
func (file *gltfFile) bufferViewBytes(number int) ([]byte, error) {
	if number < 0 || number >= len(file.document.BufferViews) {
		return nil, failure.Wrap(InvalidGLTF, "buffer view "+strconv.Itoa(number)+" does not exist", nil)
	}
	view := file.document.BufferViews[number]
	if view.Buffer < 0 || view.Buffer >= len(file.buffers) || view.ByteOffset < 0 || view.ByteLength < 0 ||
		view.ByteLength > len(file.buffers[view.Buffer])-view.ByteOffset {
		return nil, failure.Wrap(InvalidGLTF, "buffer view "+strconv.Itoa(number)+" lies past its buffer", nil)
	}
	return file.buffers[view.Buffer][view.ByteOffset : view.ByteOffset+view.ByteLength], nil
}
