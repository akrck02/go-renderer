package loaders

import (
	"bytes"
	"errors"
	"path/filepath"
	"testing"
)

// A scene read from a reader has no folder, so ReadScene refuses a texture's picture in a file
// beside it (uriContent: "use LoadScene"). A sky image is a picture beside the file too, but
// gltf_sky.go reads it through a reader of its own, readImage, which joins the name to no folder
// and so opens it in whatever folder the program runs in: a scene that came over the network
// reads the program's own files. Both pictures beside a file are refused alike.
func TestASkyImageBesideAFileReadFromAReaderIsRefusedAsATexturesIs(test *testing.T) {
	test.Skip("hunter: a sky image read through ReadScene opens a file in the program's working folder (round 207)")
	folder := test.TempDir()
	writeTestPanorama(test, filepath.Join(folder, "night.png"))
	test.Chdir(folder)
	document := `{"asset": {"version": "2.0"}, "scene": 0, "scenes": [{"nodes": [],
		"extras": {"environment": {"sky": {"nightImage": "night.png"}}}}]}`
	world, err := ReadScene(bytes.NewReader(glbContainer([]byte(document), nil)))
	if !errors.Is(err, InvalidGLTF) {
		read := world != nil && world.Environment.Sky != nil && world.Environment.Sky.NightImage != nil
		test.Errorf("ReadScene gave %v (sky image read from the working folder: %v); want %s, as for a texture", err, read, InvalidGLTF.Name())
	}
}
