package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 61: the incremental seabed fit (5b1db8b) against a fit from nothing.

// After each change to the casters, the seabed map a planner keeps from frame to frame is fitted
// around what a planner seeing the scene for the first time fits it around: the boxes it keeps are
// the boxes of the casters now at their places, whether two swapped, one went and another came in
// the same frame, or a node's instances grew in number.
func TestTheSeabedKeptFrameToFrameIsFittedAsAFreshOne(test *testing.T) {
	world, lens := seabedWorld()
	far := graphics.Identity()
	far[14] = -70
	changes := []struct {
		name   string
		change func()
	}{
		{"two casters swap places", func() { world.Nodes[0], world.Nodes[1] = world.Nodes[1], world.Nodes[0] }},
		{"one goes and another comes in one frame", func() {
			world.Nodes[1] = &scene.Node{Transform: far, Mesh: litTriangle()}
		}},
		{"a node's instances grow in number", func() {
			aside := graphics.Identity()
			aside[12] = -40
			world.Nodes[0].Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}
			world.Nodes[0].Instances.Transforms = append(world.Nodes[0].Instances.Transforms, aside)
			world.Nodes[0].Instances.Dirty = true
		}},
	}
	kept := NewPlanner(MergingStore{})
	kept.Plan(world, lens, 400, 240, ShadowSettings{})
	for _, step := range changes {
		step.change()
		got := kept.Plan(world, lens, 400, 240, ShadowSettings{}).Seabed
		want := NewPlanner(MergingStore{}).Plan(world, lens, 400, 240, ShadowSettings{}).Seabed
		if got.Region != want.Region {
			test.Errorf("after %s the kept map is fitted around %v; a fresh one around %v", step.name, got.Region, want.Region)
		}
	}
}
