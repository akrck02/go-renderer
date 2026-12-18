package sceneplan

import (
	"math/rand/v2"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// After each change to the casters, the ground depth map a planner keeps from frame to frame is fitted
// around what a planner seeing the scene for the first time fits it around: the boxes it keeps are
// the boxes of the casters now at their places, whether two swapped, one went and another came in
// the same frame, or a node's instances grew in number.
func TestTheGroundDepthMapKeptFrameToFrameIsFittedAsAFreshOne(test *testing.T) {
	world, lens := groundDepthWorld()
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
		got := kept.Plan(world, lens, 400, 240, ShadowSettings{}).GroundDepth
		want := NewPlanner(MergingStore{}).Plan(world, lens, 400, 240, ShadowSettings{}).GroundDepth
		if got.Region != want.Region {
			test.Errorf("after %s the kept map is fitted around %v; a fresh one around %v", step.name, got.Region, want.Region)
		}
	}
}

// Frame after frame of casters coming, going (a dozen at a time ahead of the rest, where 22f39c4
// looks for each among the next eight: round 64), moving, swapping, changing their meshes or their
// nodes taking another, the map a planner keeps is fitted where a fresh planner fits it, and
// redrawn whenever that moved (when there is a map: the churn can leave the reader alone, with
// no caster): no box kept from an earlier frame outlives the caster it measured.
func TestTheGroundDepthMapKeptThroughManyFramesOfChurnIsFittedAsAFreshOne(test *testing.T) {
	const frames = 400
	world, lens := groundDepthWorld()
	random := rand.New(rand.NewPCG(1, 2))
	kept := NewPlanner(MergingStore{})
	previous := kept.Plan(world, lens, 400, 240, ShadowSettings{}).GroundDepth.Region
	for frame := range frames {
		churn(world, random)
		keepADepthReader(world)
		got := kept.Plan(world, lens, 400, 240, ShadowSettings{}).GroundDepth
		want := NewPlanner(MergingStore{}).Plan(world, lens, 400, 240, ShadowSettings{}).GroundDepth
		if got.Region != want.Region {
			test.Fatalf("frame %d: the kept map is fitted around %v; a fresh one around %v", frame, got.Region, want.Region)
		}
		if want.Available && want.Region != previous && !got.Redraw {
			test.Fatalf("frame %d: the region moved but the map was not redrawn", frame)
		}
		previous = want.Region
		for _, node := range world.Nodes {
			node.Mesh.TakeChanges() // the backend uploads what changed
			if node.Instances != nil {
				node.Instances.TakeChanges()
			}
		}
	}
}

// keepADepthReader adds a depth reader to a scene the churn left without one, so that every frame
// plans the ground depth map: the churn may take the reader away, or give its node another mesh.
func keepADepthReader(world *scene.Scene) {
	for _, node := range world.Nodes {
		if node.Mesh.Material.ReadsGroundDepth() {
			return
		}
	}
	world.Nodes = append(world.Nodes, depthReader())
}

// churnReach is how far from the middle a caster goes, in metres.
const churnReach = 100

// churn changes the scene's casters one way, picked at random, as a frame of a live scene might:
// which nodes there are, or what one of them is.
func churn(world *scene.Scene, random *rand.Rand) {
	pick := random.IntN(10)
	if pick == 0 || pick == 1 || pick == 6 || pick == 7 || len(world.Nodes) < 2 {
		changeWhichNodes(world, random, pick)
		return
	}
	changeANode(world.Nodes, random, pick)
}

// changeWhichNodes adds or removes casters: one, a crowd at the front, or up to a dozen at once.
func changeWhichNodes(world *scene.Scene, random *rand.Rand, pick int) {
	nodes := world.Nodes
	switch {
	case pick == 0 || len(nodes) < 2:
		world.Nodes = append(nodes, &scene.Node{Transform: randomPlace(random), Mesh: litTriangle()})
	case pick == 6: // a crowd comes in at the front, ahead of every caster
		crowd := make([]*scene.Node, random.IntN(12)+1)
		for index := range crowd {
			crowd[index] = &scene.Node{Transform: randomPlace(random), Mesh: litTriangle()}
		}
		world.Nodes = append(crowd, nodes...)
	case pick == 7: // up to a dozen go at once, from the front
		world.Nodes = nodes[min(random.IntN(12)+1, len(nodes)-1):]
	default:
		index := random.IntN(len(nodes))
		world.Nodes = append(nodes[:index:index], nodes[index+1:]...)
	}
}

// changeANode changes what a caster is or where: two swap places, one moves, its shape changes,
// it is given another mesh, it gains an instance, or one of its instances moves.
func changeANode(nodes []*scene.Node, random *rand.Rand, pick int) {
	switch pick {
	case 8: // a node is reused for another mesh
		mesh := litTriangle()
		mesh.Positions[0] = float32(random.IntN(2*churnReach) - churnReach)
		nodes[random.IntN(len(nodes))].Mesh = mesh
	case 2:
		first, second := random.IntN(len(nodes)), random.IntN(len(nodes))
		nodes[first], nodes[second] = nodes[second], nodes[first]
	case 3:
		nodes[random.IntN(len(nodes))].Transform = randomPlace(random)
	case 9:
		moveAnInstance(nodes[random.IntN(len(nodes))], random)
	case 4:
		mesh := nodes[random.IntN(len(nodes))].Mesh
		mesh.Positions[0] = float32(random.IntN(2*churnReach) - churnReach)
		mesh.Dirty = true
	default:
		node := nodes[random.IntN(len(nodes))]
		if node.Instances == nil {
			node.Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}
		}
		node.Instances.Transforms = append(node.Instances.Transforms, randomPlace(random))
		node.Instances.Dirty = true
	}
}

// moveAnInstance moves one of a node's instances, marked changed as a simulation marks it, or gives
// the node its first instances.
func moveAnInstance(node *scene.Node, random *rand.Rand) {
	if node.Instances == nil {
		node.Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}
		return
	}
	instance := random.IntN(len(node.Instances.Transforms))
	node.Instances.Transforms[instance] = randomPlace(random)
	node.Instances.MarkChanged(instance)
}

// randomPlace is a transform to a random point within churnReach of the middle, on the ground.
func randomPlace(random *rand.Rand) graphics.Matrix {
	matrix := graphics.Identity()
	matrix[12], matrix[14] = float32(random.IntN(2*churnReach)-churnReach), float32(random.IntN(2*churnReach)-churnReach)
	return matrix
}

// A mesh changed and already uploaded by another renderer (which took its Dirty mark) is told
// by its version: the caster fitted for the old version no longer holds, and the ground depth map is
// fitted again around the new one.
func TestACasterFittedBeforeItsMeshChangedNoLongerHolds(test *testing.T) {
	command := Command{Node: placedAt(cube(2), 0, 0, 0)}
	command.World = command.Node.Transform
	caster := fittedFor(command)
	if !caster.holds(command) {
		test.Fatal("a caster just fitted does not hold for its command")
	}
	command.Node.Mesh.Dirty = true
	command.Node.Mesh.TakeChanges() // another renderer uploaded the change
	if caster.holds(command) {
		test.Error("a caster fitted for its mesh's earlier version still holds")
	}
}
