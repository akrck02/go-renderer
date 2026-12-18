package water

import (
	"os"
	"runtime"
	"testing"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/backend/metal"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/overlay"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// init keeps the program's first goroutine on the first thread, the one macOS lets open windows,
// for TestMain.
func init() { runtime.LockOSThread() }

// metalShadingErrors holds, by name, what a Metal scene renderer said of each water shading it
// drew, metalShadingsDrawn whether it met each at all (ShadingError is nil for one never drawn);
// metalUnavailable why no renderer could be made. TestMain fills them on the first thread, as a
// window must be made there, and the test reads them.
var (
	metalShadingErrors = map[string]error{}
	metalShadingsDrawn = map[string]bool{}
	metalUnavailable   string
)

func TestMain(tests *testing.M) {
	drawWaterThroughMetal()
	os.Exit(tests.Run())
}

// drawWaterThroughMetal draws a sea, a river and a waterfall in a hidden window through Metal,
// and keeps each shading's error.
func drawWaterThroughMetal() {
	if err := glfw.Init(); err != nil {
		metalUnavailable = "no window system: " + err.Error()
		return
	}
	defer glfw.Terminate()
	glfw.WindowHint(glfw.ClientAPI, glfw.NoAPI)
	glfw.WindowHint(glfw.Visible, glfw.False)
	const side = 256
	window, err := glfw.CreateWindow(side, side, "water", nil, nil)
	if err != nil {
		metalUnavailable = "no window: " + err.Error()
		return
	}
	defer window.Destroy()
	renderer, err := metal.NewSceneRenderer(window, false, overlay.Fonts{})
	if err != nil {
		metalUnavailable = "no Metal: " + err.Error()
		return
	}
	defer renderer.Close()
	world, shadings := waterWorld()
	lens := viewpoint.Lens{Position: graphics.Vector{0, 20, 40, 1}, Target: graphics.Vector{0, 0, 0, 1},
		Up: graphics.Vector{0, 1, 0, 0}, FieldOfViewRadians: 1, Near: 0.1, Far: 2000}
	renderer.Draw(world, lens, side, side, 1)
	for name, shading := range shadings {
		metalShadingErrors[name] = renderer.ShadingError(shading)
		metalShadingsDrawn[name] = shading.GPU != nil // what the renderer built is kept there
	}
}

// waterWorld is a sea with a river and a waterfall above it, and the three shadings by name.
func waterWorld() (*scene.Scene, map[string]*scene.Shading) {
	world := scene.New()
	sea := NewSea(SeaSettings{Level: 0, Size: 200})
	sea.AddTo(world)
	river, waterfall := River(sea.WaveLength()), Waterfall()
	world.Nodes = append(world.Nodes,
		waterQuad("river", &scene.Material{Shading: river, Transparent: true}, 1),
		waterQuad("waterfall", &scene.Material{Shading: waterfall, Transparent: true}, 2))
	return world, map[string]*scene.Shading{"sea": sea.Shading(), "river": river, "waterfall": waterfall}
}

// waterQuad is a flat square of water ten units a side, at a height.
func waterQuad(name string, material *scene.Material, height float32) *scene.Node {
	mesh := &scene.Mesh{Name: name, Material: material,
		Positions: []float32{-5, height, -5, -5, height, 5, 5, height, 5, 5, height, -5},
		Normals:   []float32{0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2, 0, 2, 3}}
	return &scene.Node{Name: name, Transform: graphics.Identity(), Mesh: mesh}
}

// The water's Metal sources build into pipelines on a Mac: a sea, a river and a waterfall drawn
// through Metal each have their own shading, not the core's in their place.
func TestTheSeaTheRiverAndTheWaterfallBuildThroughMetal(test *testing.T) {
	if metalUnavailable != "" {
		test.Skip(metalUnavailable)
	}
	for _, name := range []string{"sea", "river", "waterfall"} {
		if !metalShadingsDrawn[name] {
			test.Errorf("the %s was not drawn", name)
		}
		if err := metalShadingErrors[name]; err != nil {
			test.Errorf("the %s's Metal shading did not build: %v", name, err)
		}
	}
}
