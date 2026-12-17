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

// The ground depth map costs a pass over the ground, and measuring every caster whenever one
// changes, so a frame plans it only for a surface that reads it: a scene without one, even with
// ground that changed, plans no map.
func TestAFrameWithNoSurfaceThatReadsTheGroundsDepthPlansNoGroundDepthMap(test *testing.T) {
	world := scene.New()
	mesh := litTriangle()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: mesh}}
	planner := NewPlanner(MergingStore{})
	camera := viewpoint.Lens{Position: graphics.Vector{0, 0, 5, 1}, Up: graphics.Vector{0, 1, 0, 0}}
	mesh.Dirty = true // a changed mesh made the map measure every caster again
	if plan := planner.Plan(world, camera, 400, 240, ShadowSettings{}).GroundDepth; plan.Available || plan.Redraw {
		test.Fatalf("got %+v, want no ground depth map without a surface that reads it", plan)
	}
}

// A material whose shading reads the ground's depth (a made-up lava) is enough for the
// frame to plan the map, fitted to the ground beside it: the lava itself is not drawn into it.
func TestASurfaceThatReadsTheGroundsDepthPlansTheMap(test *testing.T) {
	world := scene.New()
	lava := &scene.Material{Kind: scene.LitKind, Shading: &scene.Shading{Name: "lava", ReadsGroundDepth: true}}
	pool := &scene.Mesh{Positions: []float32{0, 1, 0, 1, 1, 0, 0, 1, 1}, Material: lava}
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: litTriangle()},
		{Transform: graphics.Identity(), Mesh: pool}}
	camera := viewpoint.Lens{Position: graphics.Vector{0, 0, 5, 1}, Up: graphics.Vector{0, 1, 0, 0}}
	if plan := NewPlanner(MergingStore{}).Plan(world, camera, 400, 240, ShadowSettings{}).GroundDepth; !plan.Available || !plan.Redraw || len(plan.Casters) != 1 {
		test.Fatalf("got %+v, want a ground depth map of the ground alone for the lava", plan)
	}
}

// depthReader is a node that follows the camera with a made-up lava whose shading reads the
// ground's depth, as a sea would: a frame with it plans the ground depth map.
func depthReader() *scene.Node {
	lava := &scene.Material{Kind: scene.LitKind, Shading: &scene.Shading{Name: "lava", ReadsGroundDepth: true}}
	return &scene.Node{Name: "lava", Transform: graphics.Identity(), FollowsCamera: true,
		Mesh: &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 0, 1}, Material: lava}}
}

// underLava is a scene with a depth reader over these casters, each a lit triangle placed by its
// transform and changed by its edit.
func underLava(edits ...func(*scene.Node)) *scene.Scene {
	world := scene.New()
	world.Nodes = append(world.Nodes, depthReader())
	for index, edit := range edits {
		node := &scene.Node{Transform: graphics.Translate(graphics.Vector{float32(10 * index), 0, 0, 0}), Mesh: litTriangle()}
		edit(node)
		world.Nodes = append(world.Nodes, node)
	}
	return world
}

// Casters a program builds oddly leave a ground depth region of finite numbers a GPU can use, fitted to
// the casters that are there: a mesh added before it is filled (a ground grown later), casters of
// no width along x and z (a pole, ground scaled to 0 as it pops in: half a width of 0 plus a
// margin of 1% of 0 made a box with no sides), a caster placed at NaN, which is left out, and
// casters of no finite vertex, which leave no ground depth map at all, as their box holds nothing.
func TestOddCastersLeaveAGroundDepthRegionOfFiniteNumbers(test *testing.T) {
	notANumber := float32(math.NaN())
	plain := func(*scene.Node) {}
	cases := []struct {
		name      string
		world     *scene.Scene
		available bool
	}{
		{"an empty mesh", underLava(plain, func(node *scene.Node) { node.Mesh.Positions = nil }), true},
		{"a pole of no width", underLava(func(node *scene.Node) { node.Mesh.Positions = []float32{0, 0, 0, 0, 5, 0, 0, 9, 0} }), true},
		{"a caster placed at NaN", underLava(plain, func(node *scene.Node) { node.Transform[12] = notANumber }), true},
		{"no finite vertex", underLava(func(node *scene.Node) {
			node.Mesh.Positions = []float32{notANumber, 0, 0, 0, notANumber, 0, 0, 0, notANumber}
		}), false},
	}
	for _, each := range cases {
		plan := NewPlanner(MergingStore{}).Plan(each.world, lookingDownMinusZ, 400, 300, ShadowSettings{}).GroundDepth
		if plan.Available != each.available {
			test.Errorf("%s: the ground depth map is available %v, want %v", each.name, plan.Available, each.available)
		}
		for _, value := range append(plan.Region.ViewProjection[:], plan.Region.Top, plan.Region.Bottom) {
			if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
				test.Errorf("%s: the ground depth region is %+v, not finite", each.name, plan.Region)
				break
			}
		}
	}
}

// instancedGroundUnderLava is one lit tile instanced twice, in a scene with a depth reader: the ground depth map
// is drawn from the tiles.
func instancedGroundUnderLava() (*scene.Scene, *scene.Node) {
	instances := &scene.Instances{Transforms: []graphics.Matrix{
		graphics.Translate(graphics.Vector{0, 0, -10, 0}),
		graphics.Translate(graphics.Vector{10, 0, -10, 0}),
	}}
	node := &scene.Node{Transform: graphics.Identity(), Mesh: litTriangle(), Instances: instances}
	world := scene.New()
	world.Nodes = []*scene.Node{node, depthReader()}
	return world, node
}

// planAndDrawMainPass plans a frame and draws the instanced node's main pass, as a backend does.
func planAndDrawMainPass(planner *Planner, world *scene.Scene, node *scene.Node) GroundDepthPlan {
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	for _, command := range frame.Commands {
		if command.Node == node {
			planner.InstanceBatches(command, frame.View, MainPass)
		}
	}
	return frame.GroundDepth
}

func TestTheGroundDepthMapIsDrawnOnceAndNotAgainWhenOnlyTheCameraMoves(test *testing.T) {
	world, node := instancedGroundUnderLava()
	planner := NewPlanner(MergingStore{})
	if plan := planAndDrawMainPass(planner, world, node); !plan.Redraw {
		test.Fatalf("got %+v, want the first frame to draw the ground depth map", plan)
	}
	moved := lookingDownMinusZ
	moved.Position = graphics.Vector{5, 0, 0, 1}
	if plan := planner.Plan(world, moved, 800, 600, ShadowSettings{}).GroundDepth; plan.Redraw || !plan.Available {
		test.Fatalf("got %+v, want the same ground depth map when only the camera moves", plan)
	}
}

// Instances a simulation moves and marks, whole (Dirty) or one by one (MarkChanged), redraw the
// ground depth map around their new place once, and the main pass takes the mark: with nothing changed the
// next frame does not draw it again.
func TestMovedInstancesRedrawTheGroundDepthMapOnceAroundTheirNewPlace(test *testing.T) {
	for name, mark := range map[string]func(*scene.Instances){
		"marked Dirty":   func(instances *scene.Instances) { instances.Dirty = true },
		"marked changed": func(instances *scene.Instances) { instances.MarkChanged(1) },
	} {
		world, node := instancedGroundUnderLava()
		planner := NewPlanner(MergingStore{})
		before := planAndDrawMainPass(planner, world, node)
		node.Instances.Transforms[1] = graphics.Translate(graphics.Vector{40, 0, -10, 0})
		mark(node.Instances)
		if after := planAndDrawMainPass(planner, world, node); !after.Redraw || after.Region == before.Region {
			test.Errorf("instances %s: got %+v, want the ground depth map drawn again around the moved tile", name, after)
		}
		if node.Instances.Dirty {
			test.Errorf("instances %s: the main pass left them dirty", name)
		}
		if again := planAndDrawMainPass(planner, world, node); again.Redraw {
			test.Errorf("instances %s: the ground depth map was drawn again with nothing changed", name)
		}
	}
}

// Instances marked Dirty in frames with no main pass drawn (planned only) redraw the ground depth map once
// for each edit: the plan takes the mark, so a second edit moves the version again, and a frame
// with no edit leaves the map as it is.
func TestInstancesMarkedDirtyRedrawTheGroundDepthMapOnceForEachEditWithNoMainPass(test *testing.T) {
	world, node := instancedGroundUnderLava()
	planner := NewPlanner(MergingStore{})
	planAndDrawMainPass(planner, world, node)
	for edit := range 2 {
		node.Instances.Dirty = true
		if plan := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{}).GroundDepth; !plan.Redraw {
			test.Fatalf("edit %d: the ground depth map was not drawn again", edit)
		}
		if plan := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{}).GroundDepth; plan.Redraw {
			test.Errorf("edit %d: the frame after it, with no new edit, drew the ground depth map again", edit)
		}
	}
}

// An instanced caster the camera never sees still has its marks taken in the frame they come,
// as every backend asks InstanceBatches for each command, in view or not, and that takes them:
// the ground depth map is drawn again once for the change, not in every frame after it (q285).
func TestAnInstancedCasterOutOfViewRedrawsTheGroundDepthMapOnceForAChange(test *testing.T) {
	world, node := instancedGroundUnderLava() // the tiles lie towards -z
	lookingAway := lookingDownMinusZ
	lookingAway.Target = graphics.Vector{0, 0, 1, 1}
	planner := NewPlanner(MergingStore{})
	frame := func() (GroundDepthPlan, int) {
		plan := planner.Plan(world, lookingAway, 800, 600, ShadowSettings{})
		drawn := 0
		for _, command := range plan.Commands { // what each backend's main pass does
			if command.Node.Instances != nil {
				for _, batch := range planner.InstanceBatches(command, plan.View, MainPass) {
					drawn += batch.Count
				}
			}
		}
		return plan.GroundDepth, drawn
	}
	frame()
	node.Instances.Transforms = append(node.Instances.Transforms, graphics.Translate(graphics.Vector{20, 0, -10, 0}))
	node.Instances.Dirty = true
	if plan, drawn := frame(); !plan.Redraw || drawn != 0 {
		test.Fatalf("the frame of the change: ground depth map %+v, %d instances drawn; want it redrawn, none in view", plan, drawn)
	}
	if node.Instances.Dirty {
		test.Fatal("the mark of instances out of view was left pending")
	}
	for later := range 3 {
		if plan, _ := frame(); plan.Redraw {
			test.Fatalf("frame %d after the change redrew the ground depth map", later+1)
		}
	}
}

// groundDepthWorld is a scene with a depth reader over two lit triangles, one moved aside, and a camera on it.
func groundDepthWorld() (*scene.Scene, viewpoint.Lens) {
	world := scene.New()
	aside := graphics.Identity()
	aside[12] = 50
	world.Nodes = []*scene.Node{
		{Transform: graphics.Identity(), Mesh: litTriangle()},
		{Transform: aside, Mesh: litTriangle()},
		depthReader(),
	}
	return world, viewpoint.Lens{Position: graphics.Vector{0, 0, 5, 1}, Up: graphics.Vector{0, 1, 0, 0}}
}

// A mesh changed once redraws the ground depth map once: the frame that sees it Dirty fits the map,
// and the backend's TakeChanges after the plan must not make the next frame fit it again.
func TestAMeshChangedOnceRedrawsTheGroundDepthMapOnce(test *testing.T) {
	world, lens := groundDepthWorld()
	planner := NewPlanner(MergingStore{})
	planner.Plan(world, lens, 400, 240, ShadowSettings{})
	mesh := world.Nodes[0].Mesh
	mesh.Dirty = true
	if plan := planner.Plan(world, lens, 400, 240, ShadowSettings{}).GroundDepth; !plan.Redraw {
		test.Fatal("the frame that saw the change did not redraw the ground depth map")
	}
	mesh.TakeChanges() // the backend uploads the mesh again
	if plan := planner.Plan(world, lens, 400, 240, ShadowSettings{}).GroundDepth; plan.Redraw {
		test.Error("the frame after the change redraws the ground depth map again")
	}
}

// A caster taken out of the scene, or moved by its node's transform (a boat, when nothing is marked
// as ground and every opaque lit mesh casts), redraws the ground depth map around what is there: added-up
// versions do not change when a caster goes, and a node's transform has no mark, so the map kept
// drawing ground that was gone, and a surface over an empty place read ground there.
func TestACasterGoneOrMovedRedrawsTheGroundDepthMap(test *testing.T) {
	for name, change := range map[string]func(*scene.Scene){
		"taken out of the scene": func(world *scene.Scene) { world.Nodes = append(world.Nodes[:1], world.Nodes[2:]...) },
		"moved by its node":      func(world *scene.Scene) { world.Nodes[1].Transform[12] = 80 },
	} {
		world, lens := groundDepthWorld()
		planner := NewPlanner(MergingStore{})
		before := planner.Plan(world, lens, 400, 240, ShadowSettings{}).GroundDepth
		change(world)
		after := planner.Plan(world, lens, 400, 240, ShadowSettings{}).GroundDepth
		if !after.Redraw || after.Region == before.Region {
			test.Errorf("with a caster %s the ground depth map is redrawn %v, around the same region %v", name, after.Redraw, after.Region == before.Region)
		}
	}
}

// A caster whose node's transform holds a NaN redraws the ground depth map once, not every frame: the
// world matrices are compared with ==, and NaN is never equal to itself.
func TestACasterWithANotANumberInItsTransformRedrawsTheGroundDepthMapOnce(test *testing.T) {
	world, lens := groundDepthWorld()
	world.Nodes[1].Transform[0] = float32(math.NaN())
	planner := NewPlanner(MergingStore{})
	planner.Plan(world, lens, 400, 240, ShadowSettings{})
	if plan := planner.Plan(world, lens, 400, 240, ShadowSettings{}).GroundDepth; plan.Redraw {
		test.Error("the ground depth map is drawn again with nothing changed")
	}
}

// Leaving a scene that reads the ground's depth for one that does not (a lava cave, then a desert)
// must let the first go too: without a reader the ground depth map is not planned, so nothing
// refills or clears what it kept.
func TestASceneThatReadsTheGroundsDepthLeftForOneThatDoesNotIsLetGo(test *testing.T) {
	planner := NewPlanner(MergingStore{})
	reading := scene.New()
	mesh := litTriangle()
	reading.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: mesh}, depthReader()}
	planAndDraw(planner, reading)
	forgotten := weak.Make(mesh)
	mesh, reading = nil, nil
	plain := scene.New()
	plain.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: litTriangle()}}
	for range 3 * framesBetweenSweeps {
		planAndDraw(planner, plain)
	}
	runtime.GC()
	if forgotten.Value() != nil {
		test.Fatal("the mesh of the reading scene left behind is still held")
	}
	runtime.KeepAlive(planner)
}

// Back at a scene that reads the ground's depth after one that does not, the ground depth map is fitted and drawn again: what it forgot
// must not make it think the map it drew before is still there.
func TestBackAtASceneThatReadsTheGroundsDepthTheMapIsDrawnAgain(test *testing.T) {
	planner := NewPlanner(MergingStore{})
	reading := scene.New()
	reading.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: litTriangle()}, depthReader()}
	plain := scene.New()
	plain.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: litTriangle()}}
	plan := func(world *scene.Scene) GroundDepthPlan {
		return planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{}).GroundDepth
	}
	first := plan(reading)
	if !first.Redraw || !first.Available {
		test.Fatalf("the first reading frame: %+v", first)
	}
	if again := plan(reading); again.Redraw || !again.Available {
		test.Fatalf("the same reading scene again: %+v", again)
	}
	if plain := plan(plain); plain.Available || plain.Redraw {
		test.Fatalf("a scene that does not read it has a ground depth map: %+v", plain)
	}
	back := plan(reading)
	if !back.Redraw || !back.Available || back.Region != first.Region || len(back.Casters) != 1 {
		test.Fatalf("back at the reading scene: %+v; want it drawn again over %+v", back, first.Region)
	}
}

// A ground tile moved under a depth reader is redrawn into both renderers' ground depth maps: the first renderer
// taking the instances' mark must not leave the second one's map as it was.
func TestAMovedGroundTileRedrawsBothRenderersGroundDepthMaps(test *testing.T) {
	world, node := instancedGroundUnderLava()
	first, second := NewPlanner(MergingStore{}), NewPlanner(MergingStore{})
	planAndDrawMainPass(first, world, node)
	planAndDrawMainPass(second, world, node)
	node.Instances.Transforms[1] = graphics.Translate(graphics.Vector{40, 0, -10, 0})
	node.Instances.MarkChanged(1)
	for index, planner := range []*Planner{first, second} {
		if plan := planAndDrawMainPass(planner, world, node); !plan.Redraw {
			test.Errorf("planner %d of 2 keeps its ground depth map as it was", index+1)
		}
	}
}

// insideRegion says whether a world point falls inside the ground depth map's view volume.
func insideRegion(region GroundDepthRegion, point graphics.Vector) bool {
	clip := region.ViewProjection.Apply(point)
	for axis := range 3 {
		if !(clip[axis] >= -clip[3] && clip[axis] <= clip[3]) {
			return false
		}
	}
	return true
}

// The ground depth map covers the whole of every instance of a ground tile, placed, turned or scaled:
// fitted to the instances' places alone, it would leave out their far sides.
func TestTheGroundDepthMapCoversEveryInstanceOfAGroundTile(test *testing.T) {
	const halfSide, scale = 5, 3
	tile := cube(2 * halfSide)
	tile.Material = &scene.Material{Kind: scene.LitKind, BaseColor: graphics.Vector{1, 1, 1, 1}}
	placed := graphics.Translate(graphics.Vector{20, 0, -20, 0})
	rotated := graphics.Translate(graphics.Vector{0, 0, -20, 0}).Multiply(graphics.RotateY(math.Pi / 4))
	scaled := graphics.Translate(graphics.Vector{40, 0, -20, 0}).Multiply(graphics.Scale(graphics.Vector{scale, scale, scale, 1}))
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: tile, Instances: &scene.Instances{Transforms: []graphics.Matrix{placed, rotated, scaled}}},
		depthReader()}
	plan := NewPlanner(MergingStore{}).Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{}).GroundDepth
	for name, corner := range map[string]graphics.Vector{
		"placed": placed.Apply(graphics.Vector{halfSide, 0, 0, 1}),                // x = 25
		"turned": rotated.Apply(graphics.Vector{halfSide, halfSide, halfSide, 1}), // x = -halfSide·√2
		"scaled": scaled.Apply(graphics.Vector{halfSide, -halfSide, halfSide, 1}), // x = 55, y = -15
	} {
		inner := graphics.Vector{corner[0] * 0.999, corner[1] * 0.999, corner[2], 1}
		if !insideRegion(plan.Region, inner) {
			test.Errorf("the %s tile's corner %v is outside the ground depth map %+v", name, corner, plan.Region)
		}
	}
}

// Ground marked walkable is all the map holds, in the scene's order: a rock or a house beside it
// would read as a seabed under the water. With nothing marked, every opaque lit mesh is ground.
func TestTheGroundDepthMapHoldsOnlyTheWalkableGroundWhenThereIsSome(test *testing.T) {
	markGround := func(node *scene.Node) { node.Ground = true }
	leave := func(*scene.Node) {}
	for _, example := range []struct {
		name    string
		edits   []func(*scene.Node)
		casters []int // the world's nodes the map holds, by index (0 is the depth reader)
	}{
		{"some ground", []func(*scene.Node){leave, markGround, leave, markGround}, []int{2, 4}},
		{"no ground", []func(*scene.Node){leave, leave}, []int{1, 2}},
	} {
		world := underLava(example.edits...)
		plan := NewPlanner(MergingStore{}).Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{}).GroundDepth
		if len(plan.Casters) != len(example.casters) {
			test.Errorf("%s: the map holds %d casters, want %d", example.name, len(plan.Casters), len(example.casters))
			continue
		}
		for index, wanted := range example.casters {
			if plan.Casters[index].Node != world.Nodes[wanted] {
				test.Errorf("%s: caster %d is not node %d", example.name, index, wanted)
			}
		}
	}
}
