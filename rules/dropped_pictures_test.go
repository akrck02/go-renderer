package rules

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Hunter q, round 365: a program that gives a material a new picture every second (a video, a
// minimap) lets go of the old ones, and gles and opengl delete their textures at the next frame
// after the collector frees them (internal/handles.Textures). The 5-web guide promises it of the
// browser and the desktop. Metal keeps its scene textures in a map by picture number that nothing
// empties but nothing else either: every picture ever drawn stays on the GPU, with its shrunk
// copy, for as long as the renderer lives.

// pictureBackends are the scene renderers that upload a scene's pictures as textures, by folder.
var pictureBackends = []string{"backend/gles", "backend/opengl", "backend/metal"}

// textureReleases are the calls through which a backend learns that the program let go of a
// picture: the shared store of internal/handles, or a cleanup of its own on the picture.
var textureReleases = []string{"handles.NewTextures(", "ReleaseWhenCollected(picture"}

// Every backend that uploads the scene's pictures lets go of a picture's texture once the program
// let go of the picture, as the shared texture store does.
func TestEveryBackendLetsGoOfTheTexturesOfDroppedPictures(test *testing.T) {
	test.Skip("hunter: backend/metal keeps every scene picture's texture until Release, as nothing tells it a picture was collected (round 365)")
	for _, folder := range pictureBackends {
		files, err := filepath.Glob(filepath.Join(folder, "*.go"))
		if err != nil {
			test.Fatal(err)
		}
		if !anySourceCalls(test, files, textureReleases) {
			test.Errorf("%s uploads the scene's pictures and calls none of %q: it keeps the textures of pictures the program let go of", folder, textureReleases)
		}
	}
}

// anySourceCalls tells whether a file that is not a test holds one of the calls.
func anySourceCalls(test *testing.T, files, calls []string) bool {
	test.Helper()
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		content, err := os.ReadFile(file)
		if err != nil {
			test.Fatal(err)
		}
		for _, call := range calls {
			if strings.Contains(string(content), call) {
				return true
			}
		}
	}
	return false
}
