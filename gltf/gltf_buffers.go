package gltf

import (
	"encoding/base64"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
)

// base64Token ends a base64 data URI's header, before the comma its bytes follow. Like the
// scheme, it is case-insensitive (RFC 2397's grammar, RFC 5234, 2.3), so ";BASE64" is one too.
const base64Token = ";base64"

// dataScheme is a data URI's scheme; schemes are case-insensitive (RFC 3986, 3.1), so "DATA:" is one too.
const dataScheme = "data:"

func isDataURI(uri string) bool {
	return len(uri) >= len(dataScheme) && strings.EqualFold(uri[:len(dataScheme)], dataScheme)
}

// uriContent is what a buffer's or a picture's URI holds: the bytes of a base64 data URI, or of
// the file it names beside the document. A file's URI is percent-encoded, as glTF's URIs are: a
// file named "my plan.bin" is written my%20plan.bin. what names the URI's owner in errors.
func (content *gltfContent) uriContent(uri, what string) ([]byte, error) {
	// an empty name names no file: joined to the folder it would read the folder itself
	if uri == "" {
		return nil, wrap(InvalidGLTF, what+": names no file", nil)
	}
	if isDataURI(uri) {
		comma := strings.IndexByte(uri, ',') // the header ends at the first comma
		if comma < len(base64Token) || !strings.EqualFold(uri[comma-len(base64Token):comma], base64Token) {
			return nil, wrap(InvalidGLTF, what+": a data URI that is not base64", nil)
		}
		decoded, err := base64.StdEncoding.DecodeString(uri[comma+1:])
		if err != nil {
			return nil, wrap(InvalidGLTF, what+"'s data URI", err)
		}
		return decoded, nil
	}
	if content.directory == "" {
		return nil, wrap(NamedFileRefused, what+" ("+uri+"): open the scene with LoadScene", nil)
	}
	name, err := url.PathUnescape(uri)
	if err != nil {
		return nil, wrap(InvalidGLTF, what+": a URI that is not percent-encoded ("+uri+")", err)
	}
	return readWholeFile(filepath.Join(content.directory, filepath.FromSlash(name)), what+" ("+uri+")")
}

// loadBuffers reads the buffers a document names by URI: in a data URI, or in a file beside it.
// A buffer without a URI is a .glb's own binary chunk, already read.
func (content *gltfContent) loadBuffers() error {
	for bufferNumber, buffer := range content.document.Buffers {
		if buffer.URI == "" {
			continue
		}
		data, err := content.uriContent(buffer.URI, "buffer "+strconv.Itoa(bufferNumber))
		if err != nil {
			return err
		}
		for len(content.buffers) <= bufferNumber {
			content.buffers = append(content.buffers, nil)
		}
		content.buffers[bufferNumber] = data
		content.memory.fileBytes += int64(len(data))
	}
	return nil
}

type gltfBufferViewDefinition struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
	ByteStride int `json:"byteStride"`
}

type gltfBufferDefinition struct {
	URI string `json:"uri"` // a buffer's byteLength is not needed: its views are checked against its bytes
}
