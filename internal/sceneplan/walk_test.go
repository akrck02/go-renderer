package sceneplan

import (
	"fmt"
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// recordingDrawer writes down what a walk asks of the GPU, one line a call, naming nodes and
// materials by the names the test gives them.
type recordingDrawer struct {
	names map[any]string
	calls []string
}

func (drawer *recordingDrawer) SetBlending(blending Blending) {
	drawer.calls = append(drawer.calls, fmt.Sprintf("blend %d", blending))
}

func (drawer *recordingDrawer) BeginCommand(command Command) {
	drawer.calls = append(drawer.calls, "begin "+drawer.names[command.Node])
}

func (drawer *recordingDrawer) SwitchMaterial(_ Command, material *scene.Material) {
	drawer.calls = append(drawer.calls, "switch to "+drawer.names[material])
}

func (drawer *recordingDrawer) Draw(batch Batch, material *scene.Material) {
	kind := "mesh"
	if batch.Handle != nil {
		kind = "batch"
	}
	drawer.calls = append(drawer.calls, "draw "+kind+" in "+drawer.names[material])
}

// glassOf is a pane of a material in front of lookingDownMinusZ, at a depth.
func glassOf(material *scene.Material, z float32) *scene.Node {
	mesh := litTriangle()
	mesh.Material = material
	return &scene.Node{Transform: graphics.Translate(graphics.Vector{0, 0, z, 0}), Mesh: mesh}
}

// The blending changes only between commands that blend differently, and is off after the walk;
// a mesh out of view begins its command but draws nothing.
func TestAWalkSwitchesTheBlendingOnlyWhenItChangesAndCullsWhatIsOutOfView(test *testing.T) {
	alpha := &scene.Material{Kind: scene.LitKind, Transparent: true, BaseColor: graphics.Vector{1, 1, 1, 0.5}}
	additive := &scene.Material{Kind: scene.LitKind, Transparent: true, Additive: true, BaseColor: graphics.Vector{1, 1, 1, 0.5}}
	solid, behind := placedAt(cube(2), 0, 0, -10), placedAt(cube(2), 0, 0, 50)
	farGlass, nearGlass, nearestGlass := glassOf(alpha, -40), glassOf(alpha, -30), glassOf(additive, -20)
	world := scene.New()
	world.Nodes = []*scene.Node{solid, behind, farGlass, nearGlass, nearestGlass}
	planner := NewPlanner(countingStore{})
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	drawer := &recordingDrawer{names: map[any]string{solid: "solid", behind: "behind", farGlass: "far glass",
		nearGlass: "near glass", nearestGlass: "nearest glass", alpha: "alpha", additive: "additive"}}
	drawer.names[frame.Opaque[0].Material] = "default" // the material of a mesh that has none
	planner.Walk(frame.Commands, frame.View, drawer)
	want := []string{"begin solid", "draw mesh in default", "begin behind",
		"blend 1", "begin far glass", "draw mesh in alpha", "begin near glass", "draw mesh in alpha",
		"blend 2", "begin nearest glass", "draw mesh in additive", "blend 0"}
	if !slices.Equal(drawer.calls, want) {
		test.Errorf("the walk asked\n%q\nwant\n%q", drawer.calls, want)
	}
	if statistics := planner.Statistics(0); statistics.DrawCalls != 4 {
		test.Errorf("the walk counted %d draw calls, want the 4 meshes in view", statistics.DrawCalls)
	}
}

// An instanced node draws each of its batches in its level's material, switching only when the
// level's differs, and counts its instances in the pass it is drawn in.
func TestEachLevelOfAnInstancedNodeIsDrawnInItsOwnMaterialAndCountedInItsPass(test *testing.T) {
	mesh := cubeWithASimplerVersion()
	card := &scene.Material{Kind: scene.LitKind, BaseColor: graphics.Vector{0.5, 1, 0.5, 1}}
	mesh.Details[0].Mesh.Material = card
	node := &scene.Node{Mesh: mesh, Instances: &scene.Instances{Transforms: nearAndFarRows(treesInARow)}}
	world := scene.New()
	world.Nodes = []*scene.Node{node}
	planner := NewPlanner(countingStore{})
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	command := frame.Commands[0]
	drawer := &recordingDrawer{names: map[any]string{node: "forest", command.Material: "tree", card: "card"}}
	planner.DrawCommand(command, frame.View, ShadowPass, drawer)
	if drawer.calls[0] != "begin forest" || !slices.Contains(drawer.calls, "switch to card") {
		test.Fatalf("the forest's command asked %q; want it begun, then switched to the card's material", drawer.calls)
	}
	material := "tree"
	for _, call := range drawer.calls[1:] {
		switch call {
		case "switch to card":
			material = "card"
		case "draw batch in " + material:
		default:
			test.Errorf("%q, while the material set is the %s's (all calls: %q)", call, material, drawer.calls)
		}
	}
	statistics := planner.Statistics(0)
	if statistics.DrawCalls != 0 || statistics.ShadowDrawCalls != len(drawer.calls)-2 {
		test.Errorf("the shadow pass counted %d draws in the main pass and %d in its own, for %q", statistics.DrawCalls, statistics.ShadowDrawCalls, drawer.calls)
	}
}

// A node with a single mesh drawn into the sun's shadow map is counted in the shadow pass, as its
// batches are: the frame's statistics tell the camera's draws apart from the shadow's.
func TestASingleMeshDrawnInTheShadowPassIsCountedInIt(test *testing.T) {
	solid := placedAt(cube(2), 0, 0, -10)
	world := scene.New()
	world.Nodes = []*scene.Node{solid}
	planner := NewPlanner(countingStore{})
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	planner.DrawCommand(frame.Commands[0], frame.View, ShadowPass, &idleDrawer{})
	statistics := planner.Statistics(0)
	if statistics.DrawCalls != 0 || statistics.ShadowDrawCalls != 1 || statistics.ShadowTriangles != 12 {
		test.Errorf("a cube drawn in the shadow pass counted %d main draws, %d shadow draws and %d shadow triangles; want 0, 1 and 12",
			statistics.DrawCalls, statistics.ShadowDrawCalls, statistics.ShadowTriangles)
	}
}

// idleDrawer asks nothing of a GPU: what is left is the walk's own cost.
type idleDrawer struct{}

func (*idleDrawer) SetBlending(Blending)                    {}
func (*idleDrawer) BeginCommand(Command)                    {}
func (*idleDrawer) SwitchMaterial(Command, *scene.Material) {}
func (*idleDrawer) Draw(Batch, *scene.Material)             {}

func TestWalkingAFrameAllocatesNothing(test *testing.T) {
	mesh := cubeWithASimplerVersion()
	mesh.Details[0].Mesh.Material = &scene.Material{Kind: scene.LitKind, Transparent: true, BaseColor: graphics.Vector{1, 1, 1, 0.5}}
	world := scene.New()
	world.Nodes = []*scene.Node{placedAt(cube(2), 0, 0, -10), glassAt(-20),
		{Mesh: mesh, Instances: &scene.Instances{Transforms: nearAndFarRows(treesInARow)}}}
	planner := NewPlanner(MergingStore{})
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	drawer := &idleDrawer{}
	planner.Walk(frame.Commands, frame.View, drawer)
	allocations := framesAllocations(func() { planner.Walk(frame.Commands, frame.View, drawer) })
	if allocations != 0 {
		test.Fatalf("%d walks allocate %v times", framesCounted, allocations)
	}
}
