package sceneplan

import (
	"math"
	"math/rand"
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// placedTriangle is a lit triangle placed at x, z.
func placedTriangle(x, z float32) *scene.Node {
	return &scene.Node{Transform: graphics.Translate(graphics.Vector{x, 0, z, 0}), Mesh: litTriangle()}
}

// changeAtRandom changes the scene as a program might between two frames: moves a node, adds one
// anywhere or takes one out, moves an instance, or stretches a mesh.
func changeAtRandom(random *rand.Rand, world *scene.Scene, forest *scene.Node) {
	const reach = 100
	place := func() float32 { return random.Float32()*2*reach - reach }
	nodes := world.Nodes
	switch random.Intn(5) {
	case 0:
		node := nodes[random.Intn(len(nodes))]
		node.Transform = graphics.Translate(graphics.Vector{place(), place() / 10, place(), 0})
	case 1:
		world.Nodes = slices.Insert(nodes, random.Intn(len(nodes)+1), placedTriangle(place(), place()))
	case 2:
		if index := random.Intn(len(nodes)); nodes[index] != forest && len(nodes) > 2 {
			world.Nodes = append(nodes[:index:index], nodes[index+1:]...)
		}
	case 3:
		instance := random.Intn(len(forest.Instances.Transforms))
		forest.Instances.Transforms[instance] = graphics.Translate(graphics.Vector{place(), 0, place(), 0})
		forest.Instances.MarkChanged(instance)
	case 4:
		mesh := nodes[random.Intn(len(nodes))].Mesh
		mesh.Positions[3] = random.Float32() * 20
		mesh.Dirty = true
	}
}

// The seabed region fitted again caster by caster, keeping the boxes of those that did not change,
// is exactly the one a planner fitting every caster gives, after any moves, additions, removals
// and changed meshes or instances.
func TestTheSeabedRefittedCasterByCasterIsTheFullFit(test *testing.T) {
	random := rand.New(rand.NewSource(1))
	forest := &scene.Node{Transform: graphics.Identity(), Mesh: litTriangle(), Instances: &scene.Instances{}}
	for index := range 5 {
		forest.Instances.Transforms = append(forest.Instances.Transforms, graphics.Translate(graphics.Vector{float32(index) * 10, 0, -20, 0}))
	}
	world := scene.New()
	world.Environment.Water = &scene.Water{Size: 100}
	world.Nodes = []*scene.Node{forest, placedTriangle(0, 0), placedTriangle(30, 10)}
	planner := NewPlanner(MergingStore{})
	for step := range 300 {
		changeAtRandom(random, world, forest)
		got := planner.Plan(world, lookingDownMinusZ, 400, 300, ShadowSettings{}).Seabed
		want := NewPlanner(MergingStore{}).Plan(world, lookingDownMinusZ, 400, 300, ShadowSettings{}).Seabed
		if got.Available != want.Available || got.Region != want.Region {
			test.Fatalf("step %d: the refitted region is %+v, the full fit %+v", step, got.Region, want.Region)
		}
		world.Walk(func(node *scene.Node, _ graphics.Matrix) { node.Mesh.ClearDirty() }) // the backend uploads
	}
}

// Casters whose vertices are none of them numbers leave no seabed to draw, rather than a region of
// NaN: their box holds nothing.
func TestCastersWithNoFiniteVertexLeaveNoSeabed(test *testing.T) {
	notANumber := float32(math.NaN())
	broken := litTriangle()
	broken.Positions = []float32{notANumber, 0, 0, 0, notANumber, 0, 0, 0, notANumber}
	world := scene.New()
	world.Environment.Water = &scene.Water{Size: 100}
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: broken}}
	plan := NewPlanner(MergingStore{}).Plan(world, lookingDownMinusZ, 400, 300, ShadowSettings{}).Seabed
	if plan.Available || hasNotANumber(plan.Region.ViewProjection) {
		test.Errorf("casters of no finite vertex give a seabed available %v, of region %v", plan.Available, plan.Region.ViewProjection)
	}
}

// A caster whose transform holds a NaN is left out of the seabed region, which the other casters
// frame in numbers.
func TestACasterPlacedAtNotANumberIsLeftOutOfTheSeabedRegion(test *testing.T) {
	world, lens := seabedWorld()
	world.Nodes[1].Transform[12] = float32(math.NaN())
	plan := NewPlanner(MergingStore{}).Plan(world, lens, 400, 240, ShadowSettings{}).Seabed
	if !plan.Available || hasNotANumber(plan.Region.ViewProjection) {
		test.Errorf("the seabed is available %v, with region %v", plan.Available, plan.Region.ViewProjection)
	}
}
