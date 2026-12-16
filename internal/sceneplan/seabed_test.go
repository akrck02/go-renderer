package sceneplan

import (
	"math"
	"runtime"
	"testing"
	"weak"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

func litTriangle() *scene.Mesh {
	return &scene.Mesh{
		Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0},
		Normals:   []float32{0, 0, 1, 0, 0, 1, 0, 0, 1},
		Material:  &scene.Material{Kind: scene.LitKind, BaseColor: graphics.Vector{1, 1, 1, 1}},
	}
}

func TestASceneWithoutWaterHasNoSeabed(test *testing.T) {
	world := scene.New()
	mesh := litTriangle()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: mesh}}
	planner := NewPlanner(MergingStore{})
	camera := viewpoint.Lens{Position: graphics.Vector{0, 0, 5, 1}, Up: graphics.Vector{0, 1, 0, 0}}
	mesh.Dirty = true // a changed mesh made the seabed measure every caster again
	if plan := planner.Plan(world, camera, 400, 240, ShadowSettings{}).Seabed; plan.Available || plan.Redraw {
		test.Fatalf("got %+v, want no seabed without water", plan)
	}
}

// overWater is a scene with water over these casters, each a lit triangle placed by its transform
// and changed by its edit.
func overWater(edits ...func(*scene.Node)) *scene.Scene {
	world := scene.New()
	world.Environment.Water = &scene.Water{Size: 100}
	for index, edit := range edits {
		node := &scene.Node{Transform: graphics.Translate(graphics.Vector{float32(10 * index), 0, 0, 0}), Mesh: litTriangle()}
		edit(node)
		world.Nodes = append(world.Nodes, node)
	}
	return world
}

// Casters a program builds oddly leave a seabed region of finite numbers a GPU can use, fitted to
// the casters that are there: a mesh added before it is filled (a ground grown later), casters of
// no width along x and z (a pole, ground scaled to 0 as it pops in: half a width of 0 plus a
// margin of 1% of 0 made a box with no sides), a caster placed at NaN, which is left out, and
// casters of no finite vertex, which leave no seabed at all, as their box holds nothing.
func TestOddCastersLeaveASeabedRegionOfFiniteNumbers(test *testing.T) {
	notANumber := float32(math.NaN())
	plain := func(*scene.Node) {}
	cases := []struct {
		name      string
		world     *scene.Scene
		available bool
	}{
		{"an empty mesh", overWater(plain, func(node *scene.Node) { node.Mesh.Positions = nil }), true},
		{"a pole of no width", overWater(func(node *scene.Node) { node.Mesh.Positions = []float32{0, 0, 0, 0, 5, 0, 0, 9, 0} }), true},
		{"a caster placed at NaN", overWater(plain, func(node *scene.Node) { node.Transform[12] = notANumber }), true},
		{"no finite vertex", overWater(func(node *scene.Node) {
			node.Mesh.Positions = []float32{notANumber, 0, 0, 0, notANumber, 0, 0, 0, notANumber}
		}), false},
	}
	for _, each := range cases {
		plan := NewPlanner(MergingStore{}).Plan(each.world, lookingDownMinusZ, 400, 300, ShadowSettings{}).Seabed
		if plan.Available != each.available {
			test.Errorf("%s: the seabed is available %v, want %v", each.name, plan.Available, each.available)
		}
		for _, value := range append(plan.Region.ViewProjection[:], plan.Region.Top, plan.Region.Bottom) {
			if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
				test.Errorf("%s: the seabed region is %+v, not finite", each.name, plan.Region)
				break
			}
		}
	}
}

// instancedGroundOverWater is one lit tile instanced twice, in a scene with water: the seabed map
// is drawn from the tiles.
func instancedGroundOverWater() (*scene.Scene, *scene.Node) {
	instances := &scene.Instances{Transforms: []graphics.Matrix{
		graphics.Translate(graphics.Vector{0, 0, -10, 0}),
		graphics.Translate(graphics.Vector{10, 0, -10, 0}),
	}}
	node := &scene.Node{Transform: graphics.Identity(), Mesh: litTriangle(), Instances: instances}
	world := scene.New()
	world.Environment.Water = &scene.Water{Size: 100}
	world.Nodes = []*scene.Node{node}
	return world, node
}

// planAndDrawMainPass plans a frame and draws the instanced node's main pass, as a backend does.
func planAndDrawMainPass(planner *Planner, world *scene.Scene, node *scene.Node) SeabedPlan {
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	for _, command := range frame.Commands {
		if command.Node == node {
			planner.InstanceBatches(command, frame.View, MainPass)
		}
	}
	return frame.Seabed
}

func TestTheSeabedIsDrawnOnceAndNotAgainWhenOnlyTheCameraMoves(test *testing.T) {
	world, node := instancedGroundOverWater()
	planner := NewPlanner(MergingStore{})
	if plan := planAndDrawMainPass(planner, world, node); !plan.Redraw {
		test.Fatalf("got %+v, want the first frame to draw the seabed", plan)
	}
	moved := lookingDownMinusZ
	moved.Position = graphics.Vector{5, 0, 0, 1}
	if plan := planner.Plan(world, moved, 800, 600, ShadowSettings{}).Seabed; plan.Redraw || !plan.Available {
		test.Fatalf("got %+v, want the same seabed when only the camera moves", plan)
	}
}

// Instances a simulation moves and marks, whole (Dirty) or one by one (MarkChanged), redraw the
// seabed around their new place once, and the main pass takes the mark: with nothing changed the
// next frame does not draw it again.
func TestMovedInstancesRedrawTheSeabedOnceAroundTheirNewPlace(test *testing.T) {
	for name, mark := range map[string]func(*scene.Instances){
		"marked Dirty":   func(instances *scene.Instances) { instances.Dirty = true },
		"marked changed": func(instances *scene.Instances) { instances.MarkChanged(1) },
	} {
		world, node := instancedGroundOverWater()
		planner := NewPlanner(MergingStore{})
		before := planAndDrawMainPass(planner, world, node)
		node.Instances.Transforms[1] = graphics.Translate(graphics.Vector{40, 0, -10, 0})
		mark(node.Instances)
		if after := planAndDrawMainPass(planner, world, node); !after.Redraw || after.Region == before.Region {
			test.Errorf("instances %s: got %+v, want the seabed drawn again around the moved tile", name, after)
		}
		if node.Instances.Dirty {
			test.Errorf("instances %s: the main pass left them dirty", name)
		}
		if again := planAndDrawMainPass(planner, world, node); again.Redraw {
			test.Errorf("instances %s: the seabed was drawn again with nothing changed", name)
		}
	}
}

// Instances marked Dirty that no pass takes yet (planned frames with no main pass drawn) redraw
// the seabed in every frame until a pass takes the mark: their version does not move with a second edit, so
// only the pending mark tells the map they may have changed again. A backend may then refill its
// copy of them whenever the mark is pending: it does so only in frames that redraw the map anyway.
func TestInstancesLeftDirtyRedrawTheSeabedEveryFrameUntilAPassTakesThem(test *testing.T) {
	world, node := instancedGroundOverWater()
	planner := NewPlanner(MergingStore{})
	planAndDrawMainPass(planner, world, node)
	node.Instances.Dirty = true
	for frame := range 2 {
		if plan := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{}).Seabed; !plan.Redraw {
			test.Fatalf("frame %d with the mark pending: the seabed was not drawn again", frame)
		}
	}
	planAndDrawMainPass(planner, world, node)
	if plan := planAndDrawMainPass(planner, world, node); plan.Redraw {
		test.Error("the seabed was drawn again after the main pass took the mark")
	}
}

// An instanced caster the camera never sees still has its marks taken in the frame they come,
// as every backend asks InstanceBatches for each command, in view or not, and that takes them:
// the seabed is drawn again once for the change, not in every frame after it (q285).
func TestAnInstancedCasterOutOfViewRedrawsTheSeabedOnceForAChange(test *testing.T) {
	world, node := instancedGroundOverWater() // the tiles lie towards -z
	lookingAway := lookingDownMinusZ
	lookingAway.Target = graphics.Vector{0, 0, 1, 1}
	planner := NewPlanner(MergingStore{})
	frame := func() (SeabedPlan, int) {
		plan := planner.Plan(world, lookingAway, 800, 600, ShadowSettings{})
		drawn := 0
		for _, command := range plan.Commands { // what each backend's main pass does
			if command.Node.Instances != nil {
				for _, batch := range planner.InstanceBatches(command, plan.View, MainPass) {
					drawn += batch.Count
				}
			}
		}
		return plan.Seabed, drawn
	}
	frame()
	node.Instances.Transforms = append(node.Instances.Transforms, graphics.Translate(graphics.Vector{20, 0, -10, 0}))
	node.Instances.Dirty = true
	if seabed, drawn := frame(); !seabed.Redraw || drawn != 0 {
		test.Fatalf("the frame of the change: seabed %+v, %d instances drawn; want it redrawn, none in view", seabed, drawn)
	}
	if node.Instances.Dirty {
		test.Fatal("the mark of instances out of view was left pending")
	}
	for later := range 3 {
		if seabed, _ := frame(); seabed.Redraw {
			test.Fatalf("frame %d after the change redrew the seabed", later+1)
		}
	}
}

// seabedWorld is a scene with water over two lit triangles, one moved aside, and a camera on it.
func seabedWorld() (*scene.Scene, viewpoint.Lens) {
	world := scene.New()
	world.Environment.Water = &scene.Water{Size: 100}
	aside := graphics.Identity()
	aside[12] = 50
	world.Nodes = []*scene.Node{
		{Transform: graphics.Identity(), Mesh: litTriangle()},
		{Transform: aside, Mesh: litTriangle()},
	}
	return world, viewpoint.Lens{Position: graphics.Vector{0, 0, 5, 1}, Up: graphics.Vector{0, 1, 0, 0}}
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

// A caster taken out of the scene, or moved by its node's transform (a boat, when nothing is marked
// as ground and every opaque lit mesh casts), redraws the seabed map around what is there: added-up
// versions do not change when a caster goes, and a node's transform has no mark, so the map kept
// drawing ground that was gone, and the water stayed shallow over an empty place.
func TestACasterGoneOrMovedRedrawsTheSeabed(test *testing.T) {
	for name, change := range map[string]func(*scene.Scene){
		"taken out of the scene": func(world *scene.Scene) { world.Nodes = world.Nodes[:1] },
		"moved by its node":      func(world *scene.Scene) { world.Nodes[1].Transform[12] = 80 },
	} {
		world, lens := seabedWorld()
		planner := NewPlanner(MergingStore{})
		before := planner.Plan(world, lens, 400, 240, ShadowSettings{}).Seabed
		change(world)
		after := planner.Plan(world, lens, 400, 240, ShadowSettings{}).Seabed
		if !after.Redraw || after.Region == before.Region {
			test.Errorf("with a caster %s the seabed is redrawn %v, around the same region %v", name, after.Redraw, after.Region == before.Region)
		}
	}
}

// A caster whose node's transform holds a NaN redraws the seabed map once, not every frame: the
// world matrices are compared with ==, and NaN is never equal to itself.
func TestACasterWithANotANumberInItsTransformRedrawsTheSeabedOnce(test *testing.T) {
	world, lens := seabedWorld()
	world.Nodes[1].Transform[0] = float32(math.NaN())
	planner := NewPlanner(MergingStore{})
	planner.Plan(world, lens, 400, 240, ShadowSettings{})
	if plan := planner.Plan(world, lens, 400, 240, ShadowSettings{}).Seabed; plan.Redraw {
		test.Error("the seabed map is drawn again with nothing changed")
	}
}

// Leaving a scene with water for one without (a harbour, then a desert) must let the first go too:
// with no water the seabed is not planned, so nothing refills or clears what it kept.
func TestAWateredSceneLeftForADryOneIsLetGo(test *testing.T) {
	planner := NewPlanner(MergingStore{})
	watered := scene.New()
	watered.Environment.Water = &scene.Water{Size: 100}
	mesh := litTriangle()
	watered.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: mesh}}
	planAndDraw(planner, watered)
	forgotten := weak.Make(mesh)
	mesh, watered = nil, nil
	dry := scene.New()
	dry.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: litTriangle()}}
	for range 3 * framesBetweenSweeps {
		planAndDraw(planner, dry)
	}
	runtime.GC()
	if forgotten.Value() != nil {
		test.Fatal("the mesh of the watered scene left behind is still held")
	}
	runtime.KeepAlive(planner)
}

// Back at the watered scene after a dry one, the seabed is fitted and drawn again: what it forgot
// must not make it think the map it drew before is still there.
func TestBackAtAWateredSceneTheSeabedIsDrawnAgain(test *testing.T) {
	planner := NewPlanner(MergingStore{})
	watered := scene.New()
	watered.Environment.Water = &scene.Water{Size: 100}
	watered.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: litTriangle()}}
	dry := scene.New()
	dry.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: litTriangle()}}
	plan := func(world *scene.Scene) SeabedPlan {
		return planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{}).Seabed
	}
	first := plan(watered)
	if !first.Redraw || !first.Available {
		test.Fatalf("the first watered frame: %+v", first)
	}
	if again := plan(watered); again.Redraw || !again.Available {
		test.Fatalf("the same watered scene again: %+v", again)
	}
	if dried := plan(dry); dried.Available || dried.Redraw {
		test.Fatalf("a dry scene has a seabed: %+v", dried)
	}
	back := plan(watered)
	if !back.Redraw || !back.Available || back.Region != first.Region || len(back.Casters) != 1 {
		test.Fatalf("back at the watered scene: %+v; want it drawn again over %+v", back, first.Region)
	}
}

// A ground tile moved under water is redrawn into both renderers' seabed maps: the first renderer
// taking the instances' mark must not leave the second one's map as it was.
func TestAMovedGroundTileRedrawsBothRenderersSeabeds(test *testing.T) {
	world, node := instancedGroundOverWater()
	first, second := NewPlanner(MergingStore{}), NewPlanner(MergingStore{})
	planAndDrawMainPass(first, world, node)
	planAndDrawMainPass(second, world, node)
	node.Instances.Transforms[1] = graphics.Translate(graphics.Vector{40, 0, -10, 0})
	node.Instances.MarkChanged(1)
	for index, planner := range []*Planner{first, second} {
		if plan := planAndDrawMainPass(planner, world, node); !plan.Redraw {
			test.Errorf("planner %d of 2 keeps its seabed map as it was", index+1)
		}
	}
}

// insideRegion says whether a world point falls inside the seabed map's view volume.
func insideRegion(region SeabedRegion, point graphics.Vector) bool {
	clip := region.ViewProjection.Apply(point)
	for axis := range 3 {
		if !(clip[axis] >= -clip[3] && clip[axis] <= clip[3]) {
			return false
		}
	}
	return true
}

// The seabed map covers the whole of every instance of a ground tile, placed, turned or scaled:
// fitted to the instances' places alone, it would leave out their far sides.
func TestTheSeabedMapCoversEveryInstanceOfAGroundTile(test *testing.T) {
	const halfSide, scale = 5, 3
	tile := cube(2 * halfSide)
	tile.Material = &scene.Material{Kind: scene.LitKind, BaseColor: graphics.Vector{1, 1, 1, 1}}
	placed := graphics.Translate(graphics.Vector{20, 0, -20, 0})
	rotated := graphics.Translate(graphics.Vector{0, 0, -20, 0}).Multiply(graphics.RotateY(math.Pi / 4))
	scaled := graphics.Translate(graphics.Vector{40, 0, -20, 0}).Multiply(graphics.Scale(graphics.Vector{scale, scale, scale, 1}))
	world := scene.New()
	world.Environment.Water = &scene.Water{Size: 100}
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: tile, Instances: &scene.Instances{Transforms: []graphics.Matrix{placed, rotated, scaled}}}}
	plan := NewPlanner(MergingStore{}).Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{}).Seabed
	for name, corner := range map[string]graphics.Vector{
		"placed": placed.Apply(graphics.Vector{halfSide, 0, 0, 1}),                // x = 25
		"turned": rotated.Apply(graphics.Vector{halfSide, halfSide, halfSide, 1}), // x = -halfSide·√2
		"scaled": scaled.Apply(graphics.Vector{halfSide, -halfSide, halfSide, 1}), // x = 55, y = -15
	} {
		inner := graphics.Vector{corner[0] * 0.999, corner[1] * 0.999, corner[2], 1}
		if !insideRegion(plan.Region, inner) {
			test.Errorf("the %s tile's corner %v is outside the seabed map %+v", name, corner, plan.Region)
		}
	}
}
