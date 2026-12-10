//go:build js && wasm

// Command web-island shows the made-up sample island in a web browser, drawn through WebGL2: drag
// to turn around it, right-drag to move, the wheel to come closer. Build and serve it with:
//
//	GOOS=js GOARCH=wasm go build -tags smallfonts -o cmd/web-island/island.wasm ./cmd/web-island
//	cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" cmd/web-island/
//	python3 -m http.server -d cmd/web-island 8080
//
// The smallfonts tag builds in fonts cut to what the island writes (Latin-1 and common icons):
// 1.7 MB to download, compressed, instead of 2.4.
package main

import (
	"log"

	"github.com/akrck02/go-renderer/backend/gles"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/overlay"
	"github.com/akrck02/go-renderer/platform/browser"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/scene/sample"
	"github.com/akrck02/go-renderer/viewpoint"
	"github.com/akrck02/go-renderer/viewpoint/camera"
	"github.com/akrck02/go-renderer/window"
)

func main() {
	defer showPanicOnPage()
	if err := run(); err != nil {
		browser.ShowWhyItStopped(err)
		log.Fatal(err)
	}
}

// showPanicOnPage tells the page's visitor about a panic too, then lets it go on to the console
// with its stack.
func showPanicOnPage() {
	if value := recover(); value != nil {
		browser.ShowWhyItStopped(value)
		panic(value)
	}
}

func run() error {
	canvas, err := browser.OpenCanvas("view")
	if err != nil {
		return err
	}
	// a program that ends takes its listeners off the page: an event after it ended (the context
	// lost) would call into it and fill the console with "Go program has already exited"
	defer canvas.Detach()
	functions, err := canvas.WebGL(true)
	if err != nil {
		return err
	}
	renderer, err := gles.NewSceneRenderer(functions, overlay.Fonts{})
	if err != nil {
		return err
	}
	functions.OnRestored(func() { // the browser gave back a context it took: its objects are gone
		remade, err := gles.NewSceneRenderer(functions, overlay.Fonts{})
		if err != nil {
			log.Print(err)
			return
		}
		renderer = remade
	})
	world := sample.Island()
	app := orbitingApplication(world)
	draw := func() error {
		state := app.Input
		renderer.OverlayScale = float32(state.FramebufferWidth) / float32(max(state.WindowWidth, 1))
		renderer.Draw(world, app.Camera, state.FramebufferWidth, state.FramebufferHeight)
		return nil
	}
	return browser.Run(canvas, app, draw)
}

// orbitingApplication is an application whose camera orbits the scene, drawing only while the
// camera moves.
func orbitingApplication(world *scene.Scene) *window.Application {
	orbit, size := orbitAround(world)
	app := &window.Application{Input: input.NewState(), Options: window.Options{DrawOnDemand: true},
		Camera: viewpoint.Lens{Near: size * 0.001, Far: size * 10}}
	var shown viewpoint.Lens
	app.Update = func(app *window.Application, step float64) error {
		orbit.Update(app.Input, step, &app.Camera)
		if app.Camera != shown {
			// the camera is still moving (it eases to a stop): draw the next frame too
			app.Input.RequestFrame(0)
			shown = app.Camera
		}
		return nil
	}
	return app
}

// unmeasuredSceneSize is the size, in scene units, the orbit is fitted to when the scene has none
// to measure (scene.Footprint), as in the desktop viewer.
const unmeasuredSceneSize = 10

// orbitAround places an orbit camera over the middle of the scene, as the desktop viewer does.
func orbitAround(world *scene.Scene) (*camera.Orbit, float32) {
	minimum, maximum := world.Bounds()
	center, size := scene.Footprint(minimum, maximum)
	if size == 0 {
		size = unmeasuredSceneSize
	}
	orbit := camera.NewOrbit(center, size*1.1)
	orbit.MaximumDistance = float64(size) * 3
	orbit.Ground = world.GroundHeight
	return orbit, size
}
