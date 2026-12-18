package gltf

import (
	"bytes"
	"image"
	"slices"
	"strconv"
	"strings"

	"github.com/akrck02/go-renderer/draw2d"
)

type gltfImageDefinition struct {
	URI        string `json:"uri"`
	BufferView *int   `json:"bufferView"`
	// MimeType is the picture's format, image/png or image/jpeg: required with a buffer view,
	// and the picture's own format whenever it is given
	MimeType string `json:"mimeType"`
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
	if err := content.admitPicture(encoded, "texture picture "+name, declaredFormat(definition.MimeType, definition.URI)); err != nil {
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
		if definition.URI != "" { // glTF: bufferView "MUST NOT be defined when uri is defined"
			return nil, name, wrap(InvalidGLTF, "a texture's picture "+name+" also names a uri", nil)
		}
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

// readImage reads a sky image the scene names, as a texture's picture is read (uriPicture): a
// data URI, or a file in the glTF's folder, where even an absolute name is taken as relative to
// it. A scene read from bytes has no folder, so a file it names is refused, never looked for in
// the folder the program runs in.
func (content *gltfContent) readImage(uri string) (image.Image, error) {
	encoded, name, err := content.uriPicture(uri, "a sky image")
	if err != nil {
		return nil, err
	}
	if err := content.admitPicture(encoded, "sky image "+name, declaredFormat("", uri)); err != nil {
		return nil, err
	}
	decoded, err := draw2d.DecodePicture(bytes.NewReader(encoded))
	if err != nil {
		return nil, wrap(ImageNotDecoded, "sky image "+name, err)
	}
	return decoded, nil
}

// pictureMediaTypeStart starts the media types that name a picture's format, image/png's.
const pictureMediaTypeStart = "image/"

// pictureMediaTypeAliases are names exporters write for a format that are not its registered
// one, which browsers read as that format: a JPEG in data:image/jpg is a JPEG declared as one.
var pictureMediaTypeAliases = map[string]string{
	"image/jpg": "image/jpeg", "image/pjpeg": "image/jpeg", "image/x-png": "image/png",
}

// declaredFormat is the format a document declares for a picture: its mimeType, which glTF says
// to prefer, or else the media type of the data URI it is in (data:image/png;base64,...), or ""
// if neither names one. A data URI's media type that names no picture (none, or
// application/octet-stream, which buffers carry) declares nothing. Both are read alike, by
// mediaType.
func declaredFormat(mimeType, uri string) string {
	if mimeType != "" {
		return mediaType(mimeType)
	}
	if !isDataURI(uri) {
		return ""
	}
	declaration, _, _ := strings.Cut(uri[len(dataScheme):], ",")
	if format := mediaType(declaration); strings.HasPrefix(format, pictureMediaTypeStart) {
		return format
	}
	return ""
}

// mediaType reads a declared media type leniently, as browsers do, where glTF's schema allows only
// image/png and image/jpeg as written: its parameters (";charset=binary") set aside, in any case,
// and a common alias (image/jpg) read as the format it stands for. A picture is refused only when
// it is of another format than the one declared.
func mediaType(declaration string) string {
	name, _, _ := strings.Cut(declaration, ";")
	name = strings.ToLower(strings.TrimSpace(name))
	if registered, isAlias := pictureMediaTypeAliases[name]; isAlias {
		return registered
	}
	return name
}
