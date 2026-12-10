package sceneplan

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

func TestAnAdditiveSurfaceIsDrawnWithTheTransparentOnes(test *testing.T) {
	additive := &scene.Material{Additive: true}
	command := Command{Material: additive, Transparent: IsTransparent(additive)}
	if !command.Transparent || BlendingOf(command) != BlendAdditive {
		test.Fatalf("an additive surface is transparent %v and blends as %v", command.Transparent, BlendingOf(command))
	}
	translucent := &scene.Material{Transparent: true}
	if blending := BlendingOf(Command{Material: translucent, Transparent: true}); blending != BlendAlpha {
		test.Fatalf("a translucent surface blends as %v", blending)
	}
	if blending := BlendingOf(Command{Material: &scene.Material{}}); blending != BlendNone {
		test.Fatalf("an opaque surface blends as %v", blending)
	}
}

// A depth bias is pulled along the way the camera looks, and the shader is told whether the
// camera sees along parallel lines (orthographic) or along lines to its eye (perspective).
func TestTheDepthBiasAxisIsTheWayTheCameraLooksAndItsProjection(test *testing.T) {
	lens := viewpoint.Lens{Position: graphics.Vector{0, 12, 0, 1}, Target: graphics.Vector{0, 0, 0, 1},
		Up: graphics.Vector{0, 0, -1, 0}}
	for orthographicHeight, wantW := range map[float32]float32{0: 0, 14: 1} {
		lens.OrthographicHeight = orthographicHeight
		matrices := ComputeCameraMatrices(lens, 100, 100)
		axis := DepthBiasAxis(matrices.View, matrices.Projection)
		if axis[0] != 0 || axis[1] != -1 || axis[2] != 0 || axis[3] != wantW {
			test.Errorf("orthographic height %v: the axis is %v, want straight down and w %v", orthographicHeight, axis, wantW)
		}
	}
}

// A simpler version of a mesh is a mesh of its own, with its own material (a far tree drawn as a
// card with a picture): the command of a far node carries its simpler version's material, a near
// one its own, and a simpler version with no material its finer version's.
func TestACommandCarriesTheMaterialOfTheVersionItsViewDraws(test *testing.T) {
	fine, simple := &scene.Material{Name: "fine"}, &scene.Material{Name: "simple"}
	near, far := placedAt(cubeWithASimplerVersion(), 0, 0, -10), placedAt(cubeWithASimplerVersion(), 0, 0, -1000)
	bare := placedAt(cubeWithASimplerVersion(), 0, 0, -1000)
	for _, node := range []*scene.Node{near, far, bare} {
		node.Mesh.Material = fine
	}
	near.Mesh.Details[0].Mesh.Material, far.Mesh.Details[0].Mesh.Material = simple, simple
	world := scene.New()
	world.Nodes = []*scene.Node{near, far, bare}
	frame := NewPlanner(countingStore{}).Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	want := map[*scene.Node]*scene.Material{near: fine, far: simple, bare: fine}
	for _, command := range frame.Commands {
		if command.Material != want[command.Node] {
			test.Errorf("a node is drawn in %q, want %q", command.Material.Name, want[command.Node].Name)
		}
	}
}

// Transparent commands are drawn farthest first, so each blends over what is behind it. One whose
// place is not a number (a node moved by a NaN, which the walk does not leave out) has a distance
// that is neither nearer nor farther than any: compared as equal to every other, it lets the sort
// leave a near pane before a far one that it stands between, and the far one is drawn over it.
// The order of the commands that do have a distance must not depend on it.
func TestATransparentCommandWithoutADistanceLeavesTheOthersFarthestFirst(test *testing.T) {
	near := Command{Transparent: true, SquaredCameraDistance: 1}
	lost := Command{Transparent: true, SquaredCameraDistance: float32(math.NaN())}
	far := Command{Transparent: true, SquaredCameraDistance: 100}
	commands := []Command{near, lost, far}
	sortOpaqueBeforeTransparent(commands)
	order := []float32{}
	for _, command := range commands {
		if !math.IsNaN(float64(command.SquaredCameraDistance)) {
			order = append(order, command.SquaredCameraDistance)
		}
	}
	if order[0] < order[1] {
		test.Errorf("the transparent commands with a distance are drawn %v, want the farthest first", order)
	}
}

// treesInARow is enough instances for a row to fill cells of its own (instancesPerCell).
const treesInARow = 2 * instancesPerCell

// nearAndFarRows are two rows of instances across the view of lookingDownMinusZ: one near, drawn
// in full, and one far away, drawn in its simplest version.
func nearAndFarRows(each int) []graphics.Matrix {
	var transforms []graphics.Matrix
	for _, distance := range []float32{10, 2000} {
		for index := range each {
			transforms = append(transforms, graphics.Translate(graphics.Vector{float32(index%8) - 4, 0, -distance - float32(index/8), 0}))
		}
	}
	return transforms
}

// instancesIn counts the instances an instanced node's commands in a list draw.
func instancesIn(planner *Planner, commands []Command, view Viewpoint, node *scene.Node) (count int, found bool) {
	for _, command := range commands {
		if command.Node != node {
			continue
		}
		found = true
		for _, batch := range planner.InstanceBatches(command, view, MainPass) {
			if batch.Handle != nil {
				count += *batch.Handle.(*int)
			}
		}
	}
	return count, found
}

// A forest's far trees drawn as see-through cards, its near ones as solid trees: the cards must
// blend, after the sky and over what is behind them, while the near trees are drawn with what is
// opaque, and cast shadows. The node's instances are one node, so it gets a command for each kind
// of level, each drawing only its own levels' cells.
func TestAnInstancedNodesTransparentLevelsAreDrawnWithTheTransparent(test *testing.T) {
	mesh := cubeWithASimplerVersion()
	mesh.Details[0].Mesh.Material = &scene.Material{Transparent: true, BaseColor: graphics.Vector{1, 1, 1, 0.5}}
	node := &scene.Node{Mesh: mesh, Instances: &scene.Instances{Transforms: nearAndFarRows(treesInARow)}}
	world := scene.New()
	world.Nodes = []*scene.Node{node}
	planner := NewPlanner(countingStore{})
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	if count, found := instancesIn(planner, frame.Opaque, frame.View, node); !found || count != treesInARow {
		test.Errorf("the opaque commands draw %d of the node's instances (found %v); want the %d near ones", count, found, treesInARow)
	}
	if count, found := instancesIn(planner, frame.Transparent, frame.View, node); !found || count != treesInARow {
		test.Errorf("the transparent commands draw %d of the node's instances (found %v); want the %d far ones", count, found, treesInARow)
	}
	for _, command := range frame.Transparent {
		if command.Node == node && BlendingOf(command) != BlendAlpha {
			test.Errorf("the far cards are drawn with blending %v", BlendingOf(command))
		}
	}
}

// A node whose levels all blend alike keeps one command, drawing every level.
func TestAnInstancedNodeWhoseLevelsAgreeHasOneCommand(test *testing.T) {
	node := &scene.Node{Mesh: cubeWithASimplerVersion(), Instances: &scene.Instances{Transforms: nearAndFarRows(treesInARow)}}
	world := scene.New()
	world.Nodes = []*scene.Node{node}
	planner := NewPlanner(countingStore{})
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	if len(frame.Commands) != 1 {
		test.Fatalf("%d commands for one node", len(frame.Commands))
	}
	if count, _ := instancesIn(planner, frame.Opaque, frame.View, node); count != 2*treesInARow {
		test.Errorf("the node's command draws %d of its %d instances", count, 2*treesInARow)
	}
}

// These lock in the plan of a frame as the backends read it, before the Planner's insides change.

func glassAt(z float32) *scene.Node {
	mesh := litTriangle()
	mesh.Material = &scene.Material{Kind: scene.LitKind, Transparent: true, BaseColor: graphics.Vector{1, 1, 1, 0.5}}
	return &scene.Node{Name: "glass", Transform: graphics.Translate(graphics.Vector{0, 0, z, 0}), Mesh: mesh}
}

func TestAFramesCommandsAreItsOpaqueThenItsTransparentFarthestFirst(test *testing.T) {
	near, far := glassAt(-5), glassAt(-50)
	world := scene.New()
	world.Nodes = []*scene.Node{near, {Transform: graphics.Identity(), Mesh: litTriangle()}, far}
	frame := NewPlanner(MergingStore{}).Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	if len(frame.Opaque) != 1 || len(frame.Transparent) != 2 || len(frame.Commands) != 3 {
		test.Fatalf("got %d opaque, %d transparent, %d in all", len(frame.Opaque), len(frame.Transparent), len(frame.Commands))
	}
	if frame.Commands[0].Node != frame.Opaque[0].Node || frame.Commands[1].Node != far || frame.Commands[2].Node != near {
		test.Fatal("the commands are not the opaque one, then the farther glass, then the nearer")
	}
}

func TestAChildIsPlannedAtItsParentsPlaceAndAHiddenOneNotAtAll(test *testing.T) {
	child := &scene.Node{Transform: graphics.Translate(graphics.Vector{0, 2, 0, 0}), Mesh: litTriangle()}
	hidden := &scene.Node{Transform: graphics.Identity(), Mesh: litTriangle(), Hidden: true}
	parent := &scene.Node{Transform: graphics.Translate(graphics.Vector{10, 0, -10, 0}), Children: []*scene.Node{child, hidden}}
	world := scene.New()
	world.Nodes = []*scene.Node{parent}
	frame := NewPlanner(MergingStore{}).Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	if len(frame.Commands) != 1 || frame.Commands[0].Node != child {
		test.Fatalf("got %d commands; want only the shown child (the parent has no mesh)", len(frame.Commands))
	}
	if origin := frame.Commands[0].World.Apply(graphics.Vector{0, 0, 0, 1}); origin != (graphics.Vector{10, 2, -10, 1}) {
		test.Fatalf("the child is planned at %v", origin)
	}
}

func TestWaterAddsAnOpaqueFloorAndATransparentSeaSurface(test *testing.T) {
	world := scene.New()
	world.Environment.Water = &scene.Water{Size: 100}
	frame := NewPlanner(MergingStore{}).Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	if len(frame.Opaque) != 1 || len(frame.Transparent) != 1 || !frame.Transparent[0].SeaSurface || frame.Opaque[0].SeaSurface {
		test.Fatalf("got %d opaque and %d transparent; want the floor, then the sea surface", len(frame.Opaque), len(frame.Transparent))
	}
}

// A Lens with no Up is seen as one with +y up, as its zero field of view and clipping planes take
// their defaults and as viewpoint.RayThrough already reads it: the view matrix of a zero up is a
// cross product of nothing, every vertex lands on the screen's middle, and the frame is empty
// while a pick through the same Lens finds the ground.
func TestALensWithNoUpIsSeenWithYUp(test *testing.T) {
	lens := viewpoint.Lens{Position: graphics.Vector{0, 5, 10, 1}, Target: graphics.Vector{0, 0, 0, 1}}
	withUp := lens
	withUp.Up = graphics.Vector{0, 1, 0, 0}
	if got, want := ComputeCameraMatrices(lens, 400, 300).View, ComputeCameraMatrices(withUp, 400, 300).View; got != want {
		test.Errorf("the view of a Lens with no Up is %v; want %v", got, want)
	}
}

// hasNotANumber tells whether a matrix holds NaN or an infinity, which a GPU cannot draw with.
func hasNotANumber(matrix graphics.Matrix) bool {
	for _, element := range matrix {
		if math.IsNaN(float64(element)) || math.IsInf(float64(element), 0) {
			return true
		}
	}
	return false
}

// A frame planned for a framebuffer of no size (a minimized window) has matrices a GPU can use:
// its aspect of 0 over 1 makes the projection's first element infinite and the view-projection
// NaN, uploaded as they are.
func TestAFrameOfNoSizeHasFiniteMatrices(test *testing.T) {
	lens := viewpoint.Lens{Position: graphics.Vector{0, 5, 10, 1}, Up: graphics.Vector{0, 1, 0, 0}}
	matrices := ComputeCameraMatrices(lens, 0, 0)
	if hasNotANumber(matrices.Projection) || hasNotANumber(matrices.ViewProjection) {
		test.Errorf("a 0×0 frame has projection %v and view-projection %v", matrices.Projection, matrices.ViewProjection)
	}
}

// halfWidthOf is how far the frame's first command that is wanted reaches from its middle along x.
func halfWidthOf(test *testing.T, frame Frame, wanted func(Command) bool) float32 {
	test.Helper()
	for _, command := range frame.Commands {
		if !wanted(command) {
			continue
		}
		var reach float32
		positions := command.Node.Mesh.Positions
		for index := 0; index < len(positions); index += 3 {
			reach = max(reach, positions[index])
		}
		return reach
	}
	test.Fatal("the frame has no such command")
	return 0
}

// isSeaSurface and isWaterFloor tell the two commands water adds apart.
func isSeaSurface(command Command) bool { return command.SeaSurface }
func isWaterFloor(command Command) bool {
	return command.Node != nil && command.Node.Name == "water floor"
}

// A sea made larger, or smaller, between frames is planned at its new size, its surface and the
// dark floor under it: kept at the first size, a grown sea ended 50 units from the camera, and
// showed the sky through its translucent surface past the old floor's edge.
func TestAResizedSeaIsPlannedAtItsNewSize(test *testing.T) {
	world := scene.New()
	world.Environment.Water = &scene.Water{Level: 0, Size: 100}
	lens := viewpoint.Lens{Position: graphics.Vector{0, 10, 10, 1}, Up: graphics.Vector{0, 1, 0, 0}, Near: 0.1, Far: 2000}
	planner := NewPlanner(MergingStore{})
	for _, size := range []float32{100, 1000, 40} {
		world.Environment.Water.Size = size
		frame := planner.Plan(world, lens, 640, 480, ShadowSettings{})
		for name, wanted := range map[string]func(Command) bool{"surface": isSeaSurface, "floor": isWaterFloor} {
			if reach := halfWidthOf(test, frame, wanted); reach != size/2 {
				test.Errorf("the %s of a sea %v across reaches %v from its middle, want %v", name, size, reach, size/2)
			}
		}
	}
}

// Once a sea is resized, the next frames of the same sea make nothing new.
func TestAFrameOfASeaAlreadyResizedAllocatesNothing(test *testing.T) {
	world := scene.New()
	world.Environment.Water = &scene.Water{Level: 0, Size: 100}
	lens := viewpoint.Lens{Position: graphics.Vector{0, 10, 10, 1}, Up: graphics.Vector{0, 1, 0, 0}, Near: 0.1, Far: 2000}
	planner := NewPlanner(MergingStore{})
	planner.Plan(world, lens, 640, 480, ShadowSettings{})
	world.Environment.Water.Size = 1000
	planner.Plan(world, lens, 640, 480, ShadowSettings{})
	allocations := testing.AllocsPerRun(10, func() { planner.Plan(world, lens, 640, 480, ShadowSettings{}) })
	if allocations != 0 {
		test.Errorf("a frame of a sea already resized allocates %v times", allocations)
	}
}

func TestAWaterGridHas256CellsASideUnlessAskedForFewer(test *testing.T) {
	if cells := len(newWaterGrid(100, 0).Indices) / 6; cells != 256*256 {
		test.Fatalf("%d cells by default, want 256 × 256", cells)
	}
	if cells := len(newWaterGrid(100, 32).Indices) / 6; cells != 32*32 {
		test.Fatalf("%d cells, want 32 × 32", cells)
	}
}

// The sun's shadow map holds what an opaque surface hides from the sun, a masked one (a leaf
// card, cut where its opacity is under its cutoff) too. A see-through surface lets the light
// through, and an unlit one (a flat colour, as a sky or a sign) does not take part in lighting.
func TestAnOpaqueSurfaceCastsAShadowAndASeeThroughOrUnlitOneDoesNot(test *testing.T) {
	cases := []struct {
		name     string
		material *scene.Material
		casts    bool
	}{
		{"opaque", &scene.Material{}, true},
		{"masked", &scene.Material{AlphaCutoff: 0.5}, true},
		{"glowing", &scene.Material{Kind: scene.GlowKind}, true},
		{"translucent", &scene.Material{Transparent: true}, false},
		{"additive", &scene.Material{Additive: true}, false},
		{"unlit", &scene.Material{Kind: scene.UnlitKind}, false},
	}
	for _, surface := range cases {
		command := Command{Material: surface.material, Transparent: IsTransparent(surface.material)}
		if CastsShadow(command) != surface.casts {
			test.Errorf("a %s surface casts a shadow: %v, want %v", surface.name, CastsShadow(command), surface.casts)
		}
	}
}

// A mesh whose versions differ in kind (a near tree solid, a far card see-through) is drawn with
// the material of its finest version of each kind: the first opaque one and the first
// transparent one, whatever versions come after, and none for a kind no version is.
func TestAMeshsFirstLevelOfEachKindIsItsFinest(test *testing.T) {
	solid, coarserSolid := &scene.Material{}, &scene.Material{}
	card, coarserCard := &scene.Material{Transparent: true}, &scene.Material{Transparent: true}
	mesh := cube(2)
	mesh.Material = solid
	mesh.Details = []scene.DetailLevel{{Mesh: &scene.Mesh{Material: card}}, {Mesh: &scene.Mesh{Material: coarserCard}},
		{Mesh: &scene.Mesh{Material: coarserSolid}}}
	if opaque, transparent := firstLevelOfEachKind(mesh); opaque != solid || transparent != card {
		test.Errorf("the finest of each kind: got %p and %p, want %p and %p", opaque, transparent, solid, card)
	}
	mesh.Material, mesh.Details = card, []scene.DetailLevel{{Mesh: &scene.Mesh{Material: coarserCard}}}
	if opaque, _ := firstLevelOfEachKind(mesh); opaque != nil {
		test.Errorf("a mesh with no opaque version has the opaque material %p", opaque)
	}
}

// The shaders divide by the wave length, so a scene without water, or with a sea of no size and
// no wave length, waves by 1 rather than by nothing; a sea's own wave length is kept.
func TestTheWaveLengthIsOneWithoutWaterAndTheSeasOwnWithIt(test *testing.T) {
	for _, each := range []struct {
		name  string
		water *scene.Water
		want  float32
	}{
		{"no water", nil, 1},
		{"a sea of no size", &scene.Water{}, 1},
		{"a sea with its wave length", &scene.Water{WaveLength: 8}, 8},
	} {
		if got := WaveLengthFor(each.water); got != each.want {
			test.Errorf("%s: wave length %v, want %v", each.name, got, each.want)
		}
	}
}
