package rules

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// framePlanners plan or draw a frame for any device from a scene and a camera's Lens, and read
// no input of their own.
var framePlanners = []string{"internal/sceneplan", "gles"}

// A Lens is maths: where the eye is, where it looks, how wide. The controllers that move one (orbit,
// walk, map, a headset's rig walk) read input.State. Both live in camera, and camera.go itself
// holds the Lens beside the controllers' helpers (the ground they stay above), so whatever
// takes a Lens takes in the input package too: the frame planner and gles depend on input through
// camera alone. Two ideas, one package: what plans or draws a frame from a Lens depends on no input.
func TestWhatPlansAFrameFromALensDependsOnNoInput(test *testing.T) {
	all := modulePackages(test)
	for _, name := range framePlanners {
		if all[name].imports["input"] {
			continue // reads input itself: not this rule's case
		}
		if all[name].dependencies["input"] {
			test.Errorf("%s depends on input, which it never imports: a Lens brings it", name)
		}
	}
}

// namesMovedToViewpoint are the names camera keeps only as aliases of viewpoint's, for programs
// written before the Lens moved (camera/viewpoint_names.go).
var namesMovedToViewpoint = regexp.MustCompile(`\bcamera\.(Lens|Rig|Ray|RayThrough|CoveringLens|Aspect|DefaultFieldOfViewRadians|DefaultNear|DefaultFar)\b`)

// The module's own code and comments name a Lens where it lives, in viewpoint. A field typed with
// camera's alias makes its package import camera, and through it input, for nothing; a comment
// that names the alias sends a reader to a file of deprecated names instead of the code. Only the
// aliases' own file says the old names, and the root main.go, which is the author's.
func TestEveryUseOfALensNameSaysViewpoint(test *testing.T) {
	for _, path := range moduleGoFiles(test) {
		if path == filepath.Join("camera", "viewpoint_names.go") || path == "main.go" {
			continue
		}
		content, err := os.ReadFile(path)
		if err != nil {
			test.Fatal(err)
		}
		for _, found := range namesMovedToViewpoint.FindAllString(string(content), -1) {
			test.Errorf("%s says %s: say viewpoint.%s", path, found, strings.TrimPrefix(found, "camera."))
		}
	}
}
