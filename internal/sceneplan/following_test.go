package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// followingGround is an endless ground that follows the camera, lying 3 below the origin and
// placed far from where the camera stands, so only following moves it under it.
func followingGround() *scene.Node {
	return &scene.Node{Name: "endless ground", Transform: graphics.Translate(graphics.Vector{500, -3, 500, 0}),
		Mesh: litTriangle(), FollowsCamera: true, Ground: true}
}

// commandOf finds the command of a node in a frame's commands.
func commandOf(test *testing.T, commands []Command, node *scene.Node) Command {
	test.Helper()
	for _, command := range commands {
		if command.Node == node {
			return command
		}
	}
	test.Fatalf("no command draws %q", node.Name)
	return Command{}
}

// A node that follows the camera (an endless ground, a sky dome) is moved under the
// camera in x and z, keeping its height, wherever its transform puts it; it is everywhere, so
// it casts no shadow, which would darken the whole scene under the sun.
func TestANodeThatFollowsTheCameraIsDrawnUnderItAndCastsNoShadow(test *testing.T) {
	ground := followingGround()
	world := scene.New()
	world.Nodes = []*scene.Node{ground}
	camera := lookingDownMinusZ
	camera.Position, camera.Target = graphics.Vector{40, 10, 70, 1}, graphics.Vector{40, 10, 69, 1}
	frame := NewPlanner(MergingStore{}).Plan(world, camera, 800, 600, ShadowSettings{})
	command := commandOf(test, frame.Commands, ground)
	if origin := command.World.Apply(graphics.Vector{0, 0, 0, 1}); origin != (graphics.Vector{40, -3, 70, 1}) {
		test.Errorf("the following node is planned at %v, want under the camera at (40, -3, 70)", origin)
	}
	if CastsShadow(command) {
		test.Error("the following node casts a shadow")
	}
}

// A node that follows the camera is never culled, however its mesh's box lies (a dome seen from
// inside, a plane under a camera looking up), and is drawn after the other surfaces of its group,
// as a surface that is everywhere wants: the ground under everything, a sheet over it.
func TestANodeThatFollowsTheCameraIsNeverCulledAndIsDrawnLastOfItsGroup(test *testing.T) {
	ground, glass := followingGround(), glassAt(-5)
	sheet := followingGround()
	sheet.Mesh.Material = &scene.Material{Kind: scene.LitKind, Transparent: true}
	world := scene.New()
	stones := placedAt(litTriangle(), 0, 0, -5) // textured, so sorted after the untextured ground
	stones.Mesh.Material.Texture = &scene.Texture{Picture: draw2d.NewBlankImage(8, 8)}
	world.Nodes = []*scene.Node{ground, sheet, stones, glass}
	camera := lookingDownMinusZ
	camera.Target = graphics.Vector{0, 1, 0, 1} // looking up, away from the ground's triangle
	planner := NewPlanner(MergingStore{})
	frame := planner.Plan(world, camera, 800, 600, ShadowSettings{})
	if _, visible := planner.MeshToDraw(commandOf(test, frame.Commands, ground), frame.View); !visible {
		test.Error("the following node is culled")
	}
	if last := frame.Opaque[len(frame.Opaque)-1].Node; last != ground {
		test.Errorf("the last opaque command draws %q, want the following ground", last.Name)
	}
	if last := frame.Transparent[len(frame.Transparent)-1].Node; last != sheet {
		test.Errorf("the last transparent command draws %q, want the following sheet", last.Name)
	}
}

// A node that follows the camera is not ground for the ground depth map, though it says it is
// walkable: it would cover the whole map, and the surfaces that read it would find no depth.
func TestANodeThatFollowsTheCameraIsNotDrawnIntoTheGroundDepthMap(test *testing.T) {
	ground := followingGround()
	world := underLava(func(*scene.Node) {})
	world.Nodes = append(world.Nodes, ground)
	frame := NewPlanner(MergingStore{}).Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	for _, caster := range frame.GroundDepth.Casters {
		if caster.Node == ground {
			test.Fatal("the following node is drawn into the ground depth map")
		}
	}
	if len(frame.GroundDepth.Casters) != 1 {
		test.Errorf("%d casters, want the one triangle under the lava", len(frame.GroundDepth.Casters))
	}
}

// A node with Instances is drawn as any other even when it says it follows the camera (the rule
// on scene.Node.FollowsCamera): it stays where its instances are, casts its shadow, is ground
// for the ground depth map, and is sorted among the other opaque surfaces, not after them. Each
// check that treats followers apart agrees, so none moves, hides or reorders it alone.
func TestAnInstancedNodeThatSaysItFollowsTheCameraIsDrawnAsAnyOther(test *testing.T) {
	trees := &scene.Node{Name: "trees", Mesh: litTriangle(), FollowsCamera: true, Ground: true,
		Instances: &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}}
	stones := placedAt(litTriangle(), 0, 0, -5)
	stones.Mesh.Material.Texture = &scene.Texture{Picture: draw2d.NewBlankImage(8, 8)} // sorted after the untextured trees
	world := underLava(func(*scene.Node) {})
	world.Nodes = append(world.Nodes, trees, stones)
	frame := NewPlanner(MergingStore{}).Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	command := commandOf(test, frame.Commands, trees)
	if followsCamera(command) || !CastsShadow(command) {
		test.Error("the instanced node is treated as one that follows the camera, and casts no shadow")
	}
	if last := frame.Opaque[len(frame.Opaque)-1].Node; last == trees {
		test.Error("the instanced node is drawn last of the opaque surfaces, as a follower is")
	}
	found := false
	for _, caster := range frame.GroundDepth.Casters {
		found = found || caster.Node == trees
	}
	if !found {
		test.Error("the instanced node is not drawn into the ground depth map")
	}
}
