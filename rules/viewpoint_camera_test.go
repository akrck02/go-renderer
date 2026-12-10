package rules

import (
	"strings"
	"testing"
)

// framePlanners plan or draw a frame for any device from a scene and a viewpoint's Lens, and read
// no input of their own.
var framePlanners = []string{"internal/sceneplan", "backend/gles"}

// A Lens is maths: where the eye is, where it looks, how wide. The controllers that move one
// (orbit, walk, map, a headset's rig walk) read input.State. The Lens lives in viewpoint and the
// controllers in viewpoint/camera, so what plans or draws a frame from a Lens takes in no input;
// were the Lens to go back beside the controllers, the frame planner and gles would depend on
// input through it alone.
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

// camera once kept viewpoint's names as deprecated aliases (camera.Lens for viewpoint.Lens), and
// the module went on writing them a release after the move. v0.5.0 dropped them: a name that
// viewpoint declares has one home, and camera declares none of them again.
func TestCameraDeclaresNoNameViewpointDeclares(test *testing.T) {
	declared := declaredNamesByPackage(test)
	for name := range declared["camera"] {
		name = strings.TrimSuffix(name, ".") // a type is recorded as "Type."
		if strings.Contains(name, ".") {
			continue // a method or a field: its type is what counts
		}
		if declared["viewpoint"][name] || declared["viewpoint"][name+"."] {
			test.Errorf("camera declares %s, which is viewpoint's: write viewpoint.%s", name, name)
		}
	}
}
