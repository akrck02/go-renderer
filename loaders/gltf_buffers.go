package loaders

import (
	"encoding/base64"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/akrck02/go-renderer/failure"
)

// dataURIBase64Start is where a data URI's base64 bytes begin, after its media type.
const dataURIBase64Start = ";base64,"

func isDataURI(uri string) bool { return strings.HasPrefix(uri, "data:") }

// uriContent is what a buffer's or a picture's URI holds: the bytes of a base64 data URI, or of
// the file it names beside the document. A file's URI is percent-encoded, as glTF's URIs are: a
// file named "my plan.bin" is written my%20plan.bin. what names the URI's owner in errors.
func (file *gltfFile) uriContent(uri, what string) ([]byte, error) {
	if isDataURI(uri) {
		start := strings.Index(uri, dataURIBase64Start)
		if start < 0 {
			return nil, failure.Wrap(InvalidGLTF, what+": a data URI that is not base64", nil)
		}
		content, err := base64.StdEncoding.DecodeString(uri[start+len(dataURIBase64Start):])
		if err != nil {
			return nil, failure.Wrap(InvalidGLTF, what+"'s data URI", err)
		}
		return content, nil
	}
	if file.directory == "" {
		return nil, failure.Wrap(InvalidGLTF, what+" lies in a file beside the .glb ("+uri+"), which needs its folder: use LoadScene", nil)
	}
	name, err := url.PathUnescape(uri)
	if err != nil {
		return nil, failure.Wrap(InvalidGLTF, what+": a URI that is not percent-encoded ("+uri+")", err)
	}
	content, err := os.ReadFile(filepath.Join(file.directory, filepath.FromSlash(name)))
	if err != nil {
		return nil, failure.Wrap(FileNotRead, what+" ("+uri+")", err)
	}
	return content, nil
}

// gltfSparseDefinition is an accessor's sparse substitutions: count of its elements, each named
// by an index, take values of their own in place of their base ones.
type gltfSparseDefinition struct {
	Count   int `json:"count"`
	Indices struct {
		BufferView    int `json:"bufferView"`
		ByteOffset    int `json:"byteOffset"`
		ComponentType int `json:"componentType"`
	} `json:"indices"`
	Values struct {
		BufferView int `json:"bufferView"`
		ByteOffset int `json:"byteOffset"`
	} `json:"values"`
}

// sparseSubstitutes are an accessor's sparse substitutions found and checked: which elements
// change, and their new values, read as the accessor's own.
type sparseSubstitutes struct {
	count   int
	indices accessorBytes // the element numbers, one unsigned number each
	values  accessorBytes // the new values, packed one element after another
}

// element is the number of the element the substitute replaces.
func (substitutes sparseSubstitutes) element(substitute int) int {
	element, _ := readIndex(substitutes.indices.at(substitute, 0), substitutes.indices.ComponentType) // checked by findSparse
	return int(element)
}

// findSparse checks an accessor's sparse substitutions: their views hold them all, and each names
// an element of the accessor. An accessor with none gives none.
func (file *gltfFile) findSparse(accessorNumber int, accessor accessorBytes) (sparseSubstitutes, error) {
	sparse := accessor.Sparse
	if sparse == nil {
		return sparseSubstitutes{}, nil
	}
	name := "accessor " + strconv.Itoa(accessorNumber) + "'s sparse "
	if sparse.Count < 0 || sparse.Count > accessor.Count {
		return sparseSubstitutes{}, failure.Wrap(InvalidGLTF, name+"count is out of range", nil)
	}
	indices, err := file.packedValues(sparse.Indices.BufferView, sparse.Indices.ByteOffset, sparse.Count,
		gltfAccessorDefinition{ComponentType: sparse.Indices.ComponentType}, 1, name+"indices")
	if err != nil {
		return sparseSubstitutes{}, err
	}
	values, err := file.packedValues(sparse.Values.BufferView, sparse.Values.ByteOffset, sparse.Count,
		accessor.gltfAccessorDefinition, accessor.components, name+"values")
	if err != nil {
		return sparseSubstitutes{}, err
	}
	for substitute := range sparse.Count {
		element, isIndex := readIndex(indices.at(substitute, 0), indices.ComponentType)
		if !isIndex || element >= uint32(accessor.Count) {
			return sparseSubstitutes{}, failure.Wrap(InvalidGLTF, name+"indices name an element the accessor does not have", nil)
		}
	}
	return sparseSubstitutes{count: sparse.Count, indices: indices, values: values}, nil
}

// packedValues finds count elements packed one after another in a buffer view, from an offset.
func (file *gltfFile) packedValues(view, offset, count int, definition gltfAccessorDefinition, components int, name string) (accessorBytes, error) {
	data, err := file.bufferViewBytes(view)
	if err != nil {
		return accessorBytes{}, err
	}
	valueSize := bytesPerComponent[definition.ComponentType]
	stride := valueSize * components
	if valueSize == 0 || offset < 0 || offset > len(data) || count > (len(data)-offset)/max(stride, 1) {
		return accessorBytes{}, failure.Wrap(InvalidGLTF, name+" do not fit in buffer view "+strconv.Itoa(view), nil)
	}
	return accessorBytes{gltfAccessorDefinition: definition, data: data, start: offset, stride: stride,
		components: components, valueSize: valueSize}, nil
}
