package loaders

import (
	"bytes"
	"image"
	"math"
	"slices"
	"strconv"

	"github.com/akrck02/go-renderer/draw2d"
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
	usage := file.baseColorUsage(primitive)
	transform := usage.Extensions.Transform
	accessor, found := primitive.Attributes["TEXCOORD_"+strconv.Itoa(usage.uvSet())]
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

// baseColorUsage is how a primitive's material lays its base colour texture; with no material or
// texture, the first UV set as it is.
func (file *gltfFile) baseColorUsage(primitive gltfPrimitiveDefinition) gltfTextureUsage {
	if primitive.Material == nil || *primitive.Material < 0 || *primitive.Material >= len(file.content.document.Materials) {
		return gltfTextureUsage{}
	}
	if usage := file.content.document.Materials[*primitive.Material].PbrMetallicRoughness.BaseColorTexture; usage != nil {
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
		textureU, textureV := uvs[index]*scale[0], uvs[index+1]*scale[1]
		uvs[index] = float32(cosine)*textureU + float32(sine)*textureV + transform.Offset[0]
		uvs[index+1] = -float32(sine)*textureU + float32(cosine)*textureV + transform.Offset[1]
	}
}

type gltfTextureDefinition struct {
	Sampler *int `json:"sampler"`
	Source  *int `json:"source"`
}

type gltfImageDefinition struct {
	URI        string `json:"uri"`
	BufferView *int   `json:"bufferView"`
	// MimeType is the picture's format, image/png or image/jpeg: required with a buffer view,
	// and the picture's own format whenever it is given
	MimeType string `json:"mimeType"`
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
	if number < 0 || number >= len(content.document.Textures) {
		return nil, wrap(InvalidGLTF, "texture "+strconv.Itoa(number)+" does not exist", nil)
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
	textures.applySampler(content, texture, definition.Sampler)
	if textures.made == nil {
		textures.made = map[int]*scene.Texture{}
	}
	textures.made[number] = texture
	return texture, nil
}

// applySampler reads how a texture wraps (along u: scene.Texture has one wrap) and whether it is
// sharp (magnified to the nearest pixel). Without a sampler a texture repeats, smooth.
func (textures *gltfTextures) applySampler(content *gltfContent, texture *scene.Texture, number *int) {
	if number == nil || *number < 0 || *number >= len(content.document.Samplers) {
		return
	}
	sampler := content.document.Samplers[*number]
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
func (textures *gltfTextures) picture(content *gltfContent, number int) (*draw2d.Image, error) {
	if picture, decoded := textures.pictures[number]; decoded {
		return picture, nil
	}
	definition := content.document.Images[number]
	encoded, name, err := content.imageContent(definition)
	if err != nil {
		return nil, err
	}
	if err := content.admitPicture(encoded, "texture picture "+name, definition.MimeType); err != nil {
		return nil, err
	}
	picture, err := draw2d.DecodeImage(bytes.NewReader(encoded))
	if err != nil {
		return nil, wrap(ImageNotDecoded, "texture picture "+name, err)
	}
	if textures.pictures == nil {
		textures.pictures = map[int]*draw2d.Image{}
	}
	textures.pictures[number] = picture
	return picture, nil
}

// admitPicture refuses a picture glTF does not allow, or that is not in the format the document
// declares for it (declared, a mimeType; "" if none), and counts what decoding one it allows takes
// against the file's allowance, before it is decoded.
func (content *gltfContent) admitPicture(encoded []byte, name, declared string) error {
	if err := checkPictureFormat(encoded, name, declared); err != nil {
		return err
	}
	return content.reservePixels(encoded, name)
}

// gltfPictureFormats are the formats glTF allows a picture in, as image.DecodeConfig names them.
var gltfPictureFormats = []string{"png", "jpeg"}

// checkPictureFormat refuses a picture that is not a PNG or a JPEG, the formats glTF allows,
// though draw2d decodes a GIF too: a scene another viewer cannot show is not read here either.
// A document that declares a format other than the picture's own is invalid, as glTF says: a
// viewer that trusts the declaration would decode it as what it is not.
func checkPictureFormat(encoded []byte, name, declared string) error {
	_, format, err := image.DecodeConfig(bytes.NewReader(encoded))
	if err != nil {
		return wrap(ImageNotDecoded, name, err)
	}
	if !slices.Contains(gltfPictureFormats, format) {
		return wrap(ImageNotDecoded, name+": a "+format+" picture, where glTF allows PNG or JPEG", nil)
	}
	if declared != "" && declared != "image/"+format {
		return wrap(InvalidGLTF, name+": a "+format+" picture declared "+declared, nil)
	}
	return nil
}

// reservePixels counts what decoding a picture takes against the file's allowance, from what its
// header declares, before it is decoded: a picture of a few kilobytes may declare 12,000 × 12,000
// pixels, hundreds of megabytes once decoded, and a 16-bit PNG takes three times what 4 bytes a
// pixel would count (draw2d.DecodingBytes).
func (content *gltfContent) reservePixels(encoded []byte, name string) error {
	decodingBytes, err := draw2d.DecodingBytes(encoded)
	if err != nil {
		return wrap(ImageNotDecoded, name, err)
	}
	return content.memory.reserve(decodingBytes, bytesPerByte, "the pixels of "+name)
}

// imageContent is an image's encoded bytes, and a name for it in errors.
func (content *gltfContent) imageContent(definition gltfImageDefinition) ([]byte, string, error) {
	if definition.BufferView != nil {
		name := "in buffer view " + strconv.Itoa(*definition.BufferView)
		if definition.MimeType == "" { // glTF requires it: nothing else says what the bytes are
			return nil, name, wrap(InvalidGLTF, "a texture's picture "+name+" declares no mimeType", nil)
		}
		encoded, err := content.bufferViewBytes(*definition.BufferView)
		return encoded, name, err
	}
	return content.uriPicture(definition.URI, "a texture's picture")
}

// uriPicture is the encoded bytes of a picture a URI names, and a name for it in errors: the URI,
// or "in a data URI" for one that carries the picture itself, whose text can be megabytes.
func (content *gltfContent) uriPicture(uri, what string) ([]byte, string, error) {
	encoded, err := content.uriContent(uri, what)
	if isDataURI(uri) {
		return encoded, "in a data URI", err
	}
	return encoded, uri, err
}
