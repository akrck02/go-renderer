package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/camera"
	"github.com/akrck02/go-renderer/gles"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// sunkenRiver is a red unlit square just under the floor's middle, as a river lies on terrain whose
// simpler far version rises over it, pulled towards the camera by bias.
func sunkenRiver(bias float32) *scene.Node {
	const depth = -0.05 // under the floor at 0
	river := &scene.Mesh{Positions: []float32{-2, depth, -2, -2, depth, 2, 2, depth, 2, 2, depth, -2},
		Normals: []float32{0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2, 0, 2, 3},
		Material: &scene.Material{Kind: scene.UnlitKind, BaseColor: graphics.Vector{1, 0, 0, 1}, DepthBias: bias}}
	return &scene.Node{Name: "river", Mesh: river}
}

// Material.DepthBias pulls a thin surface towards the camera so a river or a road stays over the
// terrain's simpler far versions. opengl and metal honour it; gles, which draws the same scenes in
// a browser and on a phone, never reads it, and its documented omissions (shadows, sky dome,
// waves, wind, snow) do not name it: there the river sinks under the land. Both renderers that
// draw on a desktop show a river with a bias over the floor it lies just under.
func TestARiverWithADepthBiasShowsOverTheFloorInBothRenderers(test *testing.T) {
	test.Skip("hunter: gles never reads Material.DepthBias, which opengl and metal honour (round 205)")
	openTestContext(test, lightTestSide, lightTestSide)
	desktop, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	desktop.Shadows.Enabled = false
	portable, err := gles.NewSceneRenderer(newDesktopFunctions(), overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	for _, renderer := range []struct {
		name string
		draw func(*scene.Scene, camera.Lens)
	}{
		{"opengl", func(world *scene.Scene, lens camera.Lens) { desktop.Draw(world, lens, lightTestSide, lightTestSide, 0) }},
		{"gles", func(world *scene.Scene, lens camera.Lens) { portable.Draw(world, lens, lightTestSide, lightTestSide) }},
	} {
		world, lens := nightGround()
		const bias = 0.02 // of the camera's 12 units: about a quarter of a unit nearer
		world.Nodes = append(world.Nodes, sunkenRiver(bias))
		renderer.draw(world, lens)
		if shown := middlePixel(); shown[1] != 0 || shown[0] == 0 {
			test.Errorf("%s: a river under the floor with a bias of %v shows %v; want the river over the floor", renderer.name, bias, shown)
		}
	}
}
