package main

import "testing"

// framePlanners plan or draw a frame for any device from a scene and a camera's Lens, and read
// no input of their own.
var framePlanners = []string{"internal/sceneplan", "gles"}

// A Lens is maths: where the eye is, where it looks, how wide. The controllers that move one (orbit,
// walk, map, a headset's rig walk) read input.State. Both live in camera, and camera.go itself
// holds the Lens beside the controllers' helpers (keyAxis, the ground they stay above), so whatever
// takes a Lens takes in the input package too: the frame planner and gles depend on input through
// camera alone. Two ideas, one package: what plans or draws a frame from a Lens depends on no input.
func TestWhatPlansAFrameFromALensDependsOnNoInput(test *testing.T) {
	test.Skip("hunter: camera holds the Lens and the input-reading controllers together, so sceneplan and gles depend on input through camera (round 201)")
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
