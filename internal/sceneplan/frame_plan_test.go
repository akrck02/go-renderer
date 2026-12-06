package sceneplan

import (
	"testing"
	"time"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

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

func TestShadowsArePlannedOnlyWhenEnabled(test *testing.T) {
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: cube(2)}}
	planner := NewPlanner(MergingStore{})
	if planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{}).Shadow.Enabled {
		test.Fatal("shadows planned with the settings off")
	}
	if !planner.Plan(world, lookingDownMinusZ, 800, 600, DefaultShadowSettings()).Shadow.Enabled {
		test.Fatal("no shadows planned with the default settings")
	}
}

func TestStatisticsCountTheDrawsOfThePlannedFrameOnly(test *testing.T) {
	world := scene.New()
	planner := NewPlanner(MergingStore{})
	triangle := litTriangle()
	planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	planner.Count(MainPass, triangle, 0)
	planner.Count(MainPass, triangle, 10)
	planner.Count(ShadowPass, triangle, 0)
	statistics := planner.Statistics(time.Millisecond)
	want := FrameStatistics{DrawCalls: 2, Triangles: 11, Instances: 10, ShadowDrawCalls: 1, ShadowTriangles: 1, CPU: time.Millisecond}
	if statistics != want {
		test.Fatalf("got %+v, want %+v", statistics, want)
	}
	planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	if statistics := planner.Statistics(0); statistics.DrawCalls != 0 || statistics.ShadowDrawCalls != 0 {
		test.Fatalf("a new plan kept the last frame's counts: %+v", statistics)
	}
}
