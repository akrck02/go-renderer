package loaders

import (
	"os"
	"path/filepath"
	"testing"
)

// skySceneNaming writes, in a folder of its own inside parent, a scene whose night sky names
// image, and gives the scene's path.
func skySceneNaming(test *testing.T, parent, image string) string {
	test.Helper()
	folder := filepath.Join(parent, "scene")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		test.Fatal(err)
	}
	document := `{"asset": {"version": "2.0"}, "scene": 0, "scenes": [{"nodes": [],
		"extras": {"environment": {"sky": {"nightImage": "` + image + `"}}}}]}`
	path := filepath.Join(folder, "sky.gltf")
	if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
		test.Fatal(err)
	}
	return path
}

// A scene opened with LoadScene is a file the program chose, so it is trusted as far as its
// files go: exporters write "../textures/grass.png" for a picture kept beside the scene's folder,
// and that must be read, as a percent-encoded "%2E%2E/" and a link to it are. A scene read from
// bytes (ReadScene) names no file at all (read_scene_files_test.go). The author decided so
// (round 211): trust follows who chose the file.
func TestASceneOpenedFromAFileReadsASkyImageOutsideItsFolder(test *testing.T) {
	parent := test.TempDir()
	writeTestPanorama(test, filepath.Join(parent, "outside.png"))
	inside := skySceneNaming(test, parent, "inside.png")
	writeTestPanorama(test, filepath.Join(filepath.Dir(inside), "inside.png"))
	names := []string{"inside.png", "../outside.png", "%2E%2E/outside.png"}
	link := filepath.Join(filepath.Dir(inside), "linked.png")
	if err := os.Symlink(filepath.Join(parent, "outside.png"), link); err == nil {
		names = append(names, "linked.png")
	}
	for _, name := range names {
		world, err := LoadScene(skySceneNaming(test, parent, name))
		if err != nil || world.Environment.Sky.NightImage == nil {
			test.Errorf("%q: the sky image was not read (%v)", name, err)
		}
	}
}
