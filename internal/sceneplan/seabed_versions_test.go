package sceneplan

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/camera"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 52: the seabed map's casters compared by their versions added up (d7b3d1e).

// seabedWorld is a scene with water over two lit triangles, one moved aside, and a camera on it.
func seabedWorld() (*scene.Scene, camera.Lens) {
	world := scene.New()
	world.Environment.Water = &scene.Water{Size: 100}
	aside := graphics.Identity()
	aside[12] = 50
	world.Nodes = []*scene.Node{
		{Transform: graphics.Identity(), Mesh: litTriangle()},
		{Transform: aside, Mesh: litTriangle()},
	}
	return world, camera.Lens{Position: graphics.Vector{0, 0, 5, 1}, Up: graphics.Vector{0, 1, 0, 0}}
}

// A mesh changed once redraws the seabed map once: the frame that sees it Dirty fits the map,
// and the backend's ClearDirty, which counts the mark in the mesh's version after the plan, must
// not make the next frame fit it again.
func TestAMeshChangedOnceRedrawsTheSeabedOnce(test *testing.T) {
	world, lens := seabedWorld()
	planner := NewPlanner(MergingStore{})
	planner.Plan(world, lens, 400, 240, ShadowSettings{})
	mesh := world.Nodes[0].Mesh
	mesh.Dirty = true
	if plan := planner.Plan(world, lens, 400, 240, ShadowSettings{}).Seabed; !plan.Redraw {
		test.Fatal("the frame that saw the change did not redraw the seabed map")
	}
	mesh.ClearDirty() // the backend uploads the mesh again
	if plan := planner.Plan(world, lens, 400, 240, ShadowSettings{}).Seabed; plan.Redraw {
		test.Error("the frame after the change redraws the seabed map again")
	}
}

// A caster taken out of the scene redraws the seabed map, around what is left: added-up versions
// do not change when a caster goes (nor when one goes at version 1 while another goes up by 1, as
// a mark another renderer took), so the map keeps drawing the ground that is gone.
func TestACasterTakenOutOfTheSceneRedrawsTheSeabed(test *testing.T) {
	world, lens := seabedWorld()
	planner := NewPlanner(MergingStore{})
	before := planner.Plan(world, lens, 400, 240, ShadowSettings{}).Seabed
	world.Nodes = world.Nodes[:1]
	after := planner.Plan(world, lens, 400, 240, ShadowSettings{}).Seabed
	if !after.Redraw || after.Region == before.Region {
		test.Errorf("with a caster gone the seabed is redrawn %v, around the same region %v", after.Redraw, after.Region == before.Region)
	}
}

// A caster moved by its node's transform (a boat, when nothing is marked as ground, and every
// opaque lit mesh casts) redraws the seabed map around its new place: the casters are compared by
// mesh, instances and their versions, and a node's transform has no mark, so the map keeps the
// caster where it was and the water stays shallow over the empty place.
func TestACasterMovedByItsNodeRedrawsTheSeabed(test *testing.T) {
	world, lens := seabedWorld()
	planner := NewPlanner(MergingStore{})
	before := planner.Plan(world, lens, 400, 240, ShadowSettings{}).Seabed
	world.Nodes[1].Transform[12] = 80 // the triangle aside moves further aside
	after := planner.Plan(world, lens, 400, 240, ShadowSettings{}).Seabed
	if !after.Redraw || after.Region == before.Region {
		test.Errorf("with a caster moved the seabed is redrawn %v, around the same region %v", after.Redraw, after.Region == before.Region)
	}
}

// Hunter q, round 59: the world matrix kept for each caster (cf231c3).

// A caster whose node's transform holds a NaN redraws the seabed map once, not every frame: the
// world matrices are compared with ==, and NaN is never equal to itself.
func TestACasterWithANotANumberInItsTransformRedrawsTheSeabedOnce(test *testing.T) {
	test.Skip("hunter: a NaN in a caster's world matrix never equals itself, so the seabed map is fitted and drawn again every frame (severity 1, regression cf231c3)")
	world, lens := seabedWorld()
	world.Nodes[1].Transform[0] = float32(math.NaN())
	planner := NewPlanner(MergingStore{})
	planner.Plan(world, lens, 400, 240, ShadowSettings{})
	if plan := planner.Plan(world, lens, 400, 240, ShadowSettings{}).Seabed; plan.Redraw {
		test.Error("the seabed map is drawn again with nothing changed")
	}
}
