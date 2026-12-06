package loaders

import (
	"bytes"
	"encoding/base64"
	"testing"
)

// A URI's scheme is case-insensitive (RFC 3986, 3.1: "DATA:" is "data:"), and glTF's URIs are
// URIs. isDataURI looks for "data:" alone, so a scene whose exporter wrote "Data:" or "DATA:" has
// what it carries taken for a file's name: ReadScene refuses it as a file it may not name, though
// the picture, the buffer and the sky image are all in the scene, and LoadScene looks for a file
// called "DATA:image/png;base64,…". Every case of the scheme reads what the URI carries.
func TestADataURIIsReadWhateverTheCaseOfItsScheme(test *testing.T) {
	test.Skip("hunter: a DATA: or Data: URI is taken for a file's name (round 220)")
	encoded := base64.StdEncoding.EncodeToString(twoPixelPNG(test))
	for _, scheme := range []string{"data:", "Data:", "DATA:"} {
		for what, content := range namedFileDocuments(test, scheme+"image/png;base64,"+encoded) {
			if _, err := ReadScene(bytes.NewReader(content)); err != nil {
				test.Errorf("%s carried in a %s URI: %v", what, scheme, err)
			}
		}
	}
}
