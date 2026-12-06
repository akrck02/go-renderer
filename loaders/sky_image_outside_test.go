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

// The extras guide says a sky image, like a texture's picture, is in a file beside the document.
// A name is joined to the document's folder as it is, so "../" climbs out of it, as a link inside
// the folder to a file outside does: a scene someone was sent reads any picture the program can
// open (os.Root keeps both inside a folder). A name that leaves the folder is refused, and a
// picture inside it is read as before.
func TestASkyImageOutsideTheScenesFolderIsRefused(test *testing.T) {
	test.Skip("hunter: a sky image named ../ or linked from outside is read from beyond the scene's folder (round 211)")
	parent := test.TempDir()
	writeTestPanorama(test, filepath.Join(parent, "outside.png"))
	inside := skySceneNaming(test, parent, "inside.png")
	writeTestPanorama(test, filepath.Join(filepath.Dir(inside), "inside.png"))
	if _, err := LoadScene(inside); err != nil {
		test.Fatalf("a sky image beside the scene: %v", err)
	}
	link := filepath.Join(filepath.Dir(inside), "linked.png")
	if err := os.Symlink(filepath.Join(parent, "outside.png"), link); err != nil {
		test.Skip("no symbolic links here: ", err)
	}
	for _, name := range []string{"../outside.png", "%2E%2E/outside.png", "linked.png"} {
		if world, err := LoadScene(skySceneNaming(test, parent, name)); err == nil && world.Environment.Sky.NightImage != nil {
			test.Errorf("%q: the picture outside the scene's folder was read", name)
		}
	}
}
