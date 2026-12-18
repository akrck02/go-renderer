//go:build nintendo3ds

// Everypath calls every function and method nintendo3ds exports, each where a program would:
// once before the loop or at every frame. It is not a demo: the TinyGo allocation tests build it
// with the programs of cmd, so a path no program happens to take (the controls fed to the input,
// the 3D drawing) is still compiled in and reported. A test holds it to calling every exported
// name.
package main

import (
	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/overlay"
	"github.com/akrck02/go-renderer/platform/nintendo3ds"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// separation and focalDistance are the eyes' distance apart and the distance that stays on the
// screen in 3D, in the scene's units.
const (
	separation    = 0.1
	focalDistance = 5
)

func main() {
	screen, top, bottom, err := opened()
	if err != nil {
		println(err.Error())
		return
	}
	defer screen.Close()
	defer top.Release()
	defer bottom.Release()
	nintendo3ds.OpenSecondScreenConsole()
	nintendo3ds.StartMotionControls()
	defer nintendo3ds.StopMotionControls()
	world := scene.New()
	texture := &scene.Texture{}
	if err := nintendo3ds.CheckTexture(texture); err != nil {
		println(err.Error())
	}
	camera := viewpoint.Lens{}
	list := &draw2d.List{}
	controls, state := &nintendo3ds.Controls{}, input.NewState()
	for nintendo3ds.Running() {
		reading := nintendo3ds.ReadControls()
		controls.Apply(state, reading)
		reading.Stick()
		reading.RightStick()
		nintendo3ds.BeginFrame()
		drawAll(screen, top, bottom, world, camera, list)
		nintendo3ds.EndFrame()
		report(top)
	}
}

// opened opens both screens and a renderer for each.
func opened() (*nintendo3ds.Screen, *nintendo3ds.SceneRenderer, *nintendo3ds.FlatRenderer, error) {
	screen, err := nintendo3ds.OpenScreen()
	if err != nil {
		return nil, nil, nil, err
	}
	second, err := nintendo3ds.OpenSecondScreen()
	if err != nil {
		return nil, nil, nil, err
	}
	top, err := nintendo3ds.NewSceneRenderer(screen)
	if err != nil {
		return nil, nil, nil, err
	}
	bottom, err := nintendo3ds.NewFlatRenderer(second, overlay.Fonts{})
	if err != nil {
		return nil, nil, nil, err
	}
	return screen, top, bottom, nil
}

// drawAll draws a frame every way the package can: flat and in 3D, on each screen, and with a
// shader of its own.
func drawAll(screen *nintendo3ds.Screen, top *nintendo3ds.SceneRenderer, bottom *nintendo3ds.FlatRenderer, world *scene.Scene, camera viewpoint.Lens, list *draw2d.List) {
	depth := nintendo3ds.DepthSlider()
	top.Draw(world, camera)
	top.DrawStereo(world, camera, separation*depth, focalDistance)
	top.PaintStereo(world, camera, separation*depth, focalDistance)
	top.PaintOn(screen, world, camera)
	if screen.ClearStereo(0) {
		screen.DrawOn(nintendo3ds.RightEye)
	}
	screen.Clear(0)
	screen.DrawOn(nintendo3ds.LeftEye)
	bottom.Paint(list, draw2d.Transparent)
	bottom.PaintOn(screen, list, draw2d.Transparent)
	bottom.PaintOver(screen, list)
	drawOwnShader()
}

// drawOwnShader draws with a shader and a vertex buffer of a program's own.
func drawOwnShader() {
	shader, err := nintendo3ds.LoadShader(nil)
	if err != nil {
		return
	}
	defer shader.Free()
	buffer, err := nintendo3ds.NewVertexBuffer(nil, nil)
	if err != nil {
		return
	}
	defer buffer.Free()
	shader.Use()
	view := nintendo3ds.EyeViewProjection(viewpoint.Lens{}, nintendo3ds.LeftEye, separation, focalDistance, nintendo3ds.ScreenWidth, nintendo3ds.ScreenHeight)
	nintendo3ds.SetMatrix(shader.Uniform("projection"), nintendo3ds.GPUViewProjection(view))
	_ = nintendo3ds.GPUMatrix(nintendo3ds.OrthographicTilt(0, 1, 0, 1, -1, 1))
	_ = nintendo3ds.ReferenceOrthographicTilt(0, 1, 0, 1, -1, 1)
	buffer.DrawTriangles()
}

// report reads what a program shows of its frames.
func report(top *nintendo3ds.SceneRenderer) {
	_ = nintendo3ds.ProcessingTime() + nintendo3ds.DrawingTime()
	_ = top.PlanTime()
	_ = top.Bakes()
	_ = top.Statistics(0)
	_ = nintendo3ds.ReadMemory()
}
