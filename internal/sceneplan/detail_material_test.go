package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/scene"
)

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
