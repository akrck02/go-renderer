// Command triangle draws a triangle and a rectangle with the immediate-mode Renderer: the
// smallest program of the module. Choose the backend with -backend (only opengl draws today; the
// others say they are not implemented yet).
//
//	go run ./cmd/triangle -backend opengl
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/akrck02/go-renderer/backend/metal"
	"github.com/akrck02/go-renderer/backend/opengl"
	"github.com/akrck02/go-renderer/backend/software"
	"github.com/akrck02/go-renderer/backend/vulkan"
	"github.com/akrck02/go-renderer/backend/webgpu"
	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/immediate"
	"github.com/akrck02/go-renderer/viewpoint"
	"github.com/akrck02/go-renderer/window"
)

// The window opens on the main thread, which macOS needs for its events.
func init() { runtime.LockOSThread() }

// usageExitCode is the exit code of a command line the triangle refuses, as Go's flag package's.
const usageExitCode = 2

func main() {
	backendName := flag.String("backend", "opengl", "drawing backend: opengl, software, vulkan, metal or webgpu")
	flag.Parse()
	backend, renderer, err := backendOfCommandLine(*backendName, flag.Args())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		flag.Usage()
		os.Exit(usageExitCode)
	}
	app := &window.Application{
		Options: window.Options{
			Title: "Go Renderer", Width: 1000, Height: 800,
			Background: graphics.Vector{0.2, 0.3, 0.3, 1.0},
		},
		Callbacks: window.Callbacks{Draw: draw},
		Renderer:  renderer,
		Camera: viewpoint.Lens{
			Position: graphics.Vector{0, 0, 2, 1}, // far enough back to see the triangle at the top
			Up:       graphics.Vector{0, 1, 0, 0},
		},
	}
	if err := backend.Run(app); err != nil {
		log.Fatal(err)
	}
}

// backendOfCommandLine is the backend a command line names, once its flags are read: refused as
// UnknownBackend for a name no backend has, and as ExtraArguments when words are left after the
// flags.
func backendOfCommandLine(name string, leftOver []string) (window.Backend, immediate.Renderer, error) {
	if len(leftOver) > 0 {
		return nil, nil, failure.Wrap(ExtraArguments, strings.Join(leftOver, " "), nil)
	}
	backend, renderer, found := backendNamed(name)
	if !found {
		return nil, nil, failure.Wrap(UnknownBackend, strconv.Quote(name), nil)
	}
	return backend, renderer, nil
}

// backendNamed returns the window and the renderer of the backend called name.
func backendNamed(name string) (window.Backend, immediate.Renderer, bool) {
	switch name {
	case "opengl":
		return &opengl.Window{}, &opengl.Renderer{}, true
	case "software":
		return software.Window, software.Renderer, true
	case "vulkan":
		return vulkan.Window, vulkan.Renderer, true
	case "metal":
		return metal.Window, metal.Renderer, true
	case "webgpu":
		return webgpu.Window, webgpu.Renderer, true
	}
	return nil, nil, false
}

// draw draws the frame: a triangle at the top left and a rectangle in the middle.
func draw(app *window.Application) error {
	triangle := []graphics.Vector{
		{-0.5, 0.8, 0, 1},  // top
		{-0.65, 0.5, 0, 1}, // left
		{-0.35, 0.5, 0, 1}, // right
	}
	if err := app.Renderer.RenderTriangle(graphics.WorldSpace, triangle, nil, true); err != nil {
		return err
	}
	centre := graphics.Vector{0, 0, 0, 1}
	return app.Renderer.RenderRectangle(graphics.WorldSpace, centre, 0.4, 0.3, nil, true)
}
