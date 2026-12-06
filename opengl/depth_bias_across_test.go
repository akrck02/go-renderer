package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/gles"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// offsetRiver is a red unlit strip off the middle of the view, from x = 2 to 5, pulled towards the
// camera by bias.
func offsetRiver(bias float32) *scene.Scene {
	const left, right, half = 2, 5, 1.5
	river := &scene.Mesh{Positions: []float32{left, 0, -half, left, 0, half, right, 0, half, right, 0, -half},
		Normals: []float32{0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2, 0, 2, 3},
		Material: &scene.Material{Kind: scene.UnlitKind, BaseColor: graphics.Vector{1, 0, 0, 1}, DepthBias: bias, DoubleSided: true}}
	world := scene.New()
	world.Nodes = []*scene.Node{{Name: "river", Mesh: river}}
	return world
}

// redColumns is how many pixels of the middle row are red.
func redColumns() int {
	count := 0
	for column := range lightTestSide {
		var pixel [4]uint8
		glFinishAndRead(column, lightTestSide/2, &pixel)
		if pixel[0] > 0 && pixel[1] == 0 {
			count++
		}
	}
	return count
}

// biasLenses are a perspective camera and an orthographic map camera, both straight above the
// middle at 12 units.
func biasLenses() map[string]viewpoint.Lens {
	above := viewpoint.Lens{Position: graphics.Vector{0, 12, 0.001, 1}, Target: graphics.Vector{0, 0, 0, 1},
		Up: graphics.Vector{0, 0, -1, 0}, FieldOfViewRadians: 1, Near: 0.1, Far: 100}
	mapView := above
	mapView.OrthographicHeight = 14 // units of the world shown from top to bottom
	return map[string]viewpoint.Lens{"perspective": above, "orthographic": mapView}
}

// A depth bias pulls a surface towards the camera's position, which a perspective camera sees
// along the same ray: only its depth changes. An orthographic camera (a map) sees along parallel
// rays, so pulling towards one point slides the surface across the screen towards the middle and
// shrinks it: a river on a map drifts off its banks, more the farther it lies from the middle. A
// depth bias changes no surface's place or size on screen, whatever the camera.
func TestADepthBiasMovesNothingAcrossTheScreen(test *testing.T) {
	test.Skip("hunter: an orthographic camera slides a depth-biased surface towards its middle (round 209)")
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
	draws := map[string]func(*scene.Scene, viewpoint.Lens){
		"opengl": func(world *scene.Scene, lens viewpoint.Lens) {
			desktop.Draw(world, lens, lightTestSide, lightTestSide, 0)
		},
		"gles": func(world *scene.Scene, lens viewpoint.Lens) {
			portable.Draw(world, lens, lightTestSide, lightTestSide)
		},
	}
	const bias = 0.2 // large, so a slide is many pixels wide
	for renderer, draw := range draws {
		for camera, lens := range biasLenses() {
			draw(offsetRiver(0), lens)
			unbiased := redColumns()
			draw(offsetRiver(bias), lens)
			if biased := redColumns(); biased != unbiased {
				test.Errorf("%s, %s camera: the river is %d pixels wide with a bias, %d without", renderer, camera, biased, unbiased)
			}
		}
	}
}
