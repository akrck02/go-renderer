package loaders

import (
	"bytes"
	"strconv"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/scene"
)

// The parts of a glTF document that lay a picture over a material: the material names a texture,
// the texture a picture (an image) and how to read it (a sampler).

type gltfTextureUsage struct {
	Index int `json:"index"`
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
